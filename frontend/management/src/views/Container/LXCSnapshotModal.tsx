/** LXC 快照管理：创建 / 恢复 / 删除（操作期间容器会短暂停机） */
import { useEffect, useState } from "react";
import {
  Button,
  Empty,
  Modal,
  Popconfirm,
  Space,
  Table,
  Typography,
  message,
} from "antd";
import { CameraOutlined, ReloadOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import {
  createLXCSnapshot,
  listLXCSnapshots,
  removeLXCSnapshot,
  restoreLXCSnapshot,
} from "@/api/container";
import type { LXCSnapshot } from "@/types/container/lxc_snapshot";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean;
  container: string;
  onClose: () => void;
}

export default function LXCSnapshotModal({ open, container, onClose }: Props) {
  const [rows, setRows] = useState<LXCSnapshot[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState("");

  const load = async () => {
    if (!open) return;
    setLoading(true);
    try {
      setRows(await listLXCSnapshots(container));
    } catch (err) {
      message.error(reportError(err, "读取快照失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (open) void load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, container]);

  const create = async () => {
    setBusy("create");
    try {
      const snapshot = await createLXCSnapshot(container);
      message.success(`已创建快照 ${snapshot.name || ""}`);
      await load();
    } catch (err) {
      message.error(reportError(err, "创建快照失败"));
    } finally {
      setBusy("");
    }
  };

  const restore = async (name: string) => {
    setBusy(`restore:${name}`);
    try {
      await restoreLXCSnapshot(container, name);
      message.success(`已恢复到 ${name}，容器已重新启动（若原先运行）`);
      await load();
    } catch (err) {
      message.error(reportError(err, "恢复快照失败"));
    } finally {
      setBusy("");
    }
  };

  const remove = async (name: string) => {
    setBusy(`remove:${name}`);
    try {
      await removeLXCSnapshot(container, name);
      message.success(`已删除快照 ${name}`);
      await load();
    } catch (err) {
      message.error(reportError(err, "删除快照失败"));
    } finally {
      setBusy("");
    }
  };

  const columns: ColumnsType<LXCSnapshot> = [
    { title: "快照名", dataIndex: "name", width: 160 },
    {
      title: "创建时间",
      dataIndex: "created_at",
      render: (v?: string) => v || "-",
    },
    {
      title: "操作",
      key: "actions",
      width: 220,
      render: (_, row) => (
        <Space size={8}>
          <Popconfirm
            title={`恢复快照 ${row.name}？`}
            description="当前容器内容会被快照覆盖；容器若在运行会先停机，完成后自动启动。"
            okText="恢复"
            okButtonProps={{ danger: true }}
            onConfirm={() => void restore(row.name)}
          >
            <Button
              size="small"
              danger
              loading={busy === `restore:${row.name}`}
            >
              恢复
            </Button>
          </Popconfirm>
          <Popconfirm
            title={`删除快照 ${row.name}？`}
            description="删除后不可找回；运行中的容器会短暂停机。"
            okText="删除"
            okButtonProps={{ danger: true }}
            onConfirm={() => void remove(row.name)}
          >
            <Button size="small" loading={busy === `remove:${row.name}`}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Modal
      title={`LXC 快照 · ${container}`}
      open={open}
      onCancel={onClose}
      width={720}
      footer={null}
      destroyOnHidden
    >
      <Space style={{ marginBottom: 12 }}>
        <Popconfirm
          title="创建快照？"
          description="创建期间容器会短暂停机（若在运行，完成后自动启动）。快照占用 rootfs 同等磁盘空间。"
          okText="创建"
          onConfirm={() => void create()}
        >
          <Button
            type="primary"
            icon={<CameraOutlined />}
            loading={busy === "create"}
          >
            创建快照
          </Button>
        </Popconfirm>
        <Button
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={() => void load()}
        >
          刷新
        </Button>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          快照存放在 /var/lib/lxc/{container}/snaps
        </Typography.Text>
      </Space>
      {rows.length === 0 && !loading ? (
        <Empty description="暂无快照" />
      ) : (
        <Table
          size="small"
          rowKey="name"
          loading={loading}
          dataSource={rows}
          columns={columns}
          pagination={false}
        />
      )}
    </Modal>
  );
}
