/** 目录绑定编辑弹窗：列出 / 新增 / 移除 LXC 容器的宿主机目录挂载。 */
import { useEffect, useState } from "react";
import {
  Alert,
  Button,
  Checkbox,
  Empty,
  Input,
  message,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
} from "antd";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { addLXCBind, getLXCBinds, removeLXCBind } from "@/api/lxc_bind";
import type { DockerContainerItem } from "@/types/container/response";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { reportError } from "@/utils/error";

const ABS_PATH = /^\//;

export function LXCBindModal({
  target,
  onClose,
  onDone,
}: {
  target: DockerContainerItem | null;
  onClose: () => void;
  onDone: () => void;
}) {
  const [rows, setRows] = useState<LXCBindMount[]>([]);
  const [loading, setLoading] = useState(false);
  const [source, setSource] = useState("");
  const [targetPath, setTargetPath] = useState("");
  const [readonly, setReadonly] = useState(false);
  const [submitting, setSubmitting] = useState(false);

  const load = async (name: string) => {
    setLoading(true);
    try {
      setRows(await getLXCBinds(name));
    } catch (err) {
      message.error(reportError(err, "加载目录绑定失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (!target) return;
    setSource("");
    setTargetPath("");
    setReadonly(false);
    void load(target.name);
  }, [target]);

  const add = async () => {
    if (!target) return;
    const src = source.trim();
    const dst = targetPath.trim();
    if (!ABS_PATH.test(src) || !ABS_PATH.test(dst)) {
      message.warning("宿主机目录与容器内路径都必须是绝对路径");
      return;
    }
    if (src.includes("..") || dst.includes("..")) {
      message.warning("路径不能包含 ..");
      return;
    }
    setSubmitting(true);
    try {
      await addLXCBind({
        name: target.name,
        source: src,
        target: dst,
        readonly,
      });
      message.success(
        target.state === "running"
          ? "已添加，运行中的容器已重启生效"
          : "已添加，下次启动容器时生效",
      );
      setSource("");
      setTargetPath("");
      setReadonly(false);
      await load(target.name);
      onDone();
    } catch (err) {
      message.error(reportError(err, "添加目录绑定失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const remove = async (row: LXCBindMount) => {
    if (!target) return;
    setSubmitting(true);
    try {
      await removeLXCBind({ name: target.name, source: row.source });
      message.success(
        target.state === "running"
          ? "已移除，运行中的容器已重启生效"
          : "已移除，下次启动容器时生效",
      );
      await load(target.name);
      onDone();
    } catch (err) {
      message.error(reportError(err, "移除目录绑定失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`目录绑定${target ? ` · ${target.name}` : ""}`}
      open={!!target}
      width={860}
      footer={null}
      onCancel={onClose}
      destroyOnHidden
    >
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        <Alert
          type="info"
          showIcon
          message="面板只写入 lxc.mount.entry，不会创建或删除宿主机目录"
          description="运行中的容器修改后会自动重启使配置生效；源目录被删除后挂载会失效。"
        />
        <Space.Compact style={{ width: "100%" }}>
          <Input
            style={{ width: "36%" }}
            placeholder="宿主机目录绝对路径，如 /vdb/data"
            value={source}
            onChange={(e) => setSource(e.target.value)}
          />
          <Input
            style={{ width: "30%" }}
            placeholder="容器内路径，如 /data"
            value={targetPath}
            onChange={(e) => setTargetPath(e.target.value)}
          />
          <Checkbox
            checked={readonly}
            onChange={(e) => setReadonly(e.target.checked)}
            style={{ margin: "0 12px", alignSelf: "center" }}
          >
            只读
          </Checkbox>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            loading={submitting}
            onClick={() => void add()}
          >
            添加
          </Button>
        </Space.Compact>
        <Table<LXCBindMount>
          rowKey="source"
          size="small"
          loading={loading}
          dataSource={rows}
          pagination={false}
          locale={{ emptyText: <Empty description="暂无目录绑定" /> }}
          columns={[
            {
              title: "宿主机目录",
              dataIndex: "source",
              ellipsis: true,
              render: (v: string) => <Tag>{v}</Tag>,
            },
            {
              title: "容器内路径",
              dataIndex: "target",
              width: 220,
            },
            {
              title: "模式",
              dataIndex: "readonly",
              width: 90,
              render: (v: boolean) => (v ? "只读" : "读写"),
            },
            {
              title: "操作",
              width: 80,
              render: (_, row) => (
                <Popconfirm
                  title="移除这条目录绑定？"
                  description="只删除容器配置，不会删除宿主机目录。"
                  okText="移除"
                  cancelText="取消"
                  onConfirm={() => void remove(row)}
                >
                  <Button
                    danger
                    type="link"
                    size="small"
                    icon={<DeleteOutlined />}
                    disabled={submitting}
                  >
                    移除
                  </Button>
                </Popconfirm>
              ),
            },
          ]}
        />
      </Space>
    </Modal>
  );
}
