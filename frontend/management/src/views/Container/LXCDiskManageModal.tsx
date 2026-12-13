/** LXC 附加磁盘管理：列出 disk/<容器 ID>/ 下的目录卷，支持创建、挂载、卸载与删除。 */
import {
  Alert,
  App,
  Button,
  Empty,
  Form,
  Input,
  Modal,
  Table,
  message,
} from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { useEffect, useState } from "react";
import {
  attachLXCDisk,
  createLXCDisk,
  detachLXCDisk,
  listLXCDisks,
  removeLXCDisk,
} from "@/api/lxc_volume";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCAttachedDisk } from "@/types/container/lxc_volume";
import { reportError } from "@/utils/error";
import { diskColumns } from "./LXCDiskColumns";

/** 磁盘管理弹窗 */
export function LXCDiskManageModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const { modal } = App.useApp();
  const [rows, setRows] = useState<LXCAttachedDisk[]>([]);
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState("");
  const [createOpen, setCreateOpen] = useState(false);
  const [mountDisk, setMountDisk] = useState<LXCAttachedDisk | null>(null);
  const [form] = Form.useForm();
  const [mountForm] = Form.useForm();

  const reload = async () => {
    if (!target) return;
    setLoading(true);
    try {
      setRows(await listLXCDisks(target.id));
    } catch (err) {
      message.error(reportError(err, "加载磁盘列表失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!target) return;
    setCreateOpen(false);
    setMountDisk(null);
    void reload();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [target]);

  const finish = (text: string, restarted: boolean) => {
    message.success(text + (restarted ? "，容器已自动重启" : ""));
    void reload();
    onDone();
  };

  const create = async () => {
    if (!target) return;
    const values = await form.validateFields();
    setBusy("create");
    try {
      const res = await createLXCDisk({
        name: target.id,
        disk_name: values.disk_name,
        target: values.target?.trim() || undefined,
      });
      finish(`磁盘 ${res.disk.name} 已创建`, res.restarted);
      setCreateOpen(false);
      form.resetFields();
    } catch (err) {
      message.error(reportError(err, "创建磁盘失败"));
    } finally {
      setBusy("");
    }
  };

  const attach = async () => {
    if (!target || !mountDisk) return;
    const values = await mountForm.validateFields();
    setBusy(`attach:${mountDisk.name}`);
    try {
      const res = await attachLXCDisk({
        name: target.id,
        disk_name: mountDisk.name,
        target: values.target,
      });
      finish(
        `磁盘 ${res.disk.name} 已挂载到 ${res.disk.target}`,
        res.restarted,
      );
      setMountDisk(null);
    } catch (err) {
      message.error(reportError(err, "挂载磁盘失败"));
    } finally {
      setBusy("");
    }
  };

  const detach = (disk: LXCAttachedDisk) => {
    if (!target) return;
    modal.confirm({
      title: `卸载磁盘 ${disk.name}？`,
      content: `将从 ${disk.target} 卸载；运行中的容器会自动重启。目录数据保留。`,
      okText: "卸载",
      cancelText: "取消",
      onOk: async () => {
        setBusy(`detach:${disk.name}`);
        try {
          const res = await detachLXCDisk({
            name: target.id,
            disk_name: disk.name,
          });
          finish(`磁盘 ${disk.name} 已卸载`, res.restarted);
        } catch (err) {
          message.error(reportError(err, "卸载磁盘失败"));
        } finally {
          setBusy("");
        }
      },
    });
  };

  const remove = async (disk: LXCAttachedDisk) => {
    if (!target) return;
    setBusy(`remove:${disk.name}`);
    try {
      const res = await removeLXCDisk({
        name: target.id,
        disk_name: disk.name,
      });
      finish(`磁盘 ${disk.name} 已删除`, res.restarted);
    } catch (err) {
      message.error(reportError(err, "删除磁盘失败"));
    } finally {
      setBusy("");
    }
  };

  const columns = diskColumns({
    busy,
    onMount: (row) => {
      mountForm.setFieldsValue({ target: `/mnt/${row.name}` });
      setMountDisk(row);
    },
    onDetach: detach,
    onRemove: (row) => void remove(row),
  });

  return (
    <Modal
      open={!!target}
      width={1200}
      title={`磁盘管理${target ? ` · ${target.name}` : ""}`}
      onCancel={onClose}
      footer={[
        <Button
          key="create"
          icon={<PlusOutlined />}
          onClick={() => setCreateOpen(true)}
        >
          新建磁盘
        </Button>,
        <Button key="close" onClick={onClose}>
          关闭
        </Button>,
      ]}
    >
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 12 }}
        message="磁盘目录位于 /opt/gopanel/data/lxc/disk/<容器 ID>/<磁盘名>；挂载或卸载会写 lxc.mount.entry，运行中的容器会自动重启使配置生效。"
      />
      {createOpen && (
        <Form form={form} layout="inline" style={{ marginBottom: 12 }}>
          <Form.Item
            name="disk_name"
            rules={[{ required: true, message: "必填" }]}
          >
            <Input placeholder="磁盘名，如 data" style={{ width: 180 }} />
          </Form.Item>
          <Form.Item name="target">
            <Input
              placeholder="容器内路径（可空，如 /mnt/data）"
              style={{ width: 260 }}
            />
          </Form.Item>
          <Button
            type="primary"
            loading={busy === "create"}
            onClick={() => void create()}
          >
            创建
          </Button>
          <Button onClick={() => setCreateOpen(false)}>取消</Button>
        </Form>
      )}
      <Table
        rowKey="name"
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={false}
        locale={{ emptyText: <Empty description="暂无附加磁盘" /> }}
      />
      <Modal
        open={!!mountDisk}
        width={520}
        title={`挂载磁盘 ${mountDisk?.name ?? ""}`}
        onCancel={() => setMountDisk(null)}
        onOk={() => void attach()}
        okText="挂载"
        cancelText="取消"
        confirmLoading={busy === `attach:${mountDisk?.name ?? ""}`}
      >
        <Form form={mountForm} layout="vertical">
          <Form.Item
            name="target"
            label="容器内路径"
            rules={[
              { required: true, message: "必填" },
              {
                pattern:
                  /^\/(?!proc|sys|dev|etc|usr|bin|sbin|lib|boot|run)(?!\/)/,
                message: "请输入绝对路径，且避开系统目录",
              },
            ]}
          >
            <Input placeholder="/mnt/data" className="pm-mono" />
          </Form.Item>
        </Form>
      </Modal>
    </Modal>
  );
}
