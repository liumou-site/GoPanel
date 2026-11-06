/**
 * SSHFS 挂载列表的表格列定义，从 SshfsTab.tsx 拆出（单文件 ≤ 300 行门禁）。
 *
 * 「原因」列是核心：开机检查未挂载（主机不通 / 远程目录不存在等）时，
 * 服务端落库的原因在这里直接可见。
 */
import { Button, Space, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ApiOutlined,
  DeleteOutlined,
  EditOutlined,
  ExperimentOutlined,
} from "@ant-design/icons";
import type { SSHFSMount } from "@/types/sshfs";
import { formatDateTime } from "@/utils/format";

export interface SshfsColumnActions {
  /** 正在执行的动作（`${id}-${动作}`），驱动按钮 loading */
  actingId: string;
  /** 检查 / 挂载 / 卸载 */
  doAction: (record: SSHFSMount, action: "check" | "mount" | "unmount") => void;
  /** 编辑 */
  edit: (record: SSHFSMount) => void;
  /** 删除（确认后执行） */
  remove: (record: SSHFSMount) => void;
}

/** 认证方式标签 */
function AuthTag({ mode }: { mode: string }) {
  if (mode === "key") return <Tag color="geekblue">私钥</Tag>;
  if (mode === "password") return <Tag color="orange">密码</Tag>;
  return <Tag color="green">免密</Tag>;
}

/** 组装 SSHFS 挂载列表列 */
export function buildSshfsColumns({
  actingId,
  doAction,
  edit,
  remove,
}: SshfsColumnActions): ColumnsType<SSHFSMount> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      width: 150,
      render: (v: string) => (
        <Typography.Text strong className="ssh-mono">
          {v}
        </Typography.Text>
      ),
    },
    {
      title: "远程源",
      key: "source",
      width: 250,
      render: (_: unknown, r) => (
        <Typography.Text className="ssh-mono" copyable>
          {`${r.user ? `${r.user}@` : ""}${r.host}:${r.remote_dir}`}
        </Typography.Text>
      ),
    },
    {
      title: "挂载点",
      dataIndex: "mount_point",
      width: 170,
      render: (v: string) => (
        <Typography.Text className="ssh-mono">{v}</Typography.Text>
      ),
    },
    {
      title: "认证",
      dataIndex: "auth_mode",
      width: 90,
      render: (v: string) => <AuthTag mode={v} />,
    },
    {
      title: "开机挂载",
      key: "auto",
      width: 110,
      render: (_: unknown, r) =>
        r.enabled && r.auto_mount ? (
          <Tag color="processing">启用</Tag>
        ) : (
          <Tag>关闭</Tag>
        ),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 100,
      render: (v: string) =>
        v === "mounted" ? (
          <Tag color="success">已挂载</Tag>
        ) : (
          <Tag color="default">未挂载</Tag>
        ),
    },
    {
      title: "原因",
      dataIndex: "reason",
      render: (v: string, r) =>
        v ? (
          <Typography.Text
            type={r.status === "mounted" ? "secondary" : "warning"}
            style={{ fontSize: 12 }}
          >
            {v}
          </Typography.Text>
        ) : (
          "-"
        ),
    },
    {
      title: "最近检查",
      dataIndex: "checked_at",
      width: 160,
      render: (v: number) => formatDateTime(v),
    },
    {
      title: "操作",
      key: "action",
      width: 250,
      render: (_: unknown, r) => (
        <Space size={0} wrap>
          <Button
            type="link"
            size="small"
            icon={<ExperimentOutlined />}
            loading={actingId === `${r.id}-check`}
            onClick={() => doAction(r, "check")}
          >
            检查
          </Button>
          {r.status === "mounted" ? (
            <Button
              type="link"
              size="small"
              loading={actingId === `${r.id}-unmount`}
              onClick={() => doAction(r, "unmount")}
            >
              卸载
            </Button>
          ) : (
            <Button
              type="link"
              size="small"
              icon={<ApiOutlined />}
              loading={actingId === `${r.id}-mount`}
              onClick={() => doAction(r, "mount")}
            >
              挂载
            </Button>
          )}
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => edit(r)}
          >
            编辑
          </Button>
          <Button
            type="link"
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => remove(r)}
          >
            删除
          </Button>
        </Space>
      ),
    },
  ];
}
