/** SSH 服务状态卡片：服务/端口/环境 + 重载重启操作 */

import { Button, Card, Descriptions, Popconfirm, Space, Tag } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type { SSHEnvironment, SSHStatus } from "@/types/ssh/response";

interface SSHStatusCardProps {
  status: SSHStatus | null; /** SSH 服务状态信息（必填） */
  env: SSHEnvironment | null; /** SSH 运行环境信息（必填） */
  loading: boolean; /** 加载中状态（必填） */
  acting: boolean; /** 操作执行中状态（必填） */
  onReloadEnv: () => void; /** 刷新环境信息回调（必填） */
  onRestart: (
    action: "reload" | "restart",
  ) => void; /** 重载/重启 SSH 服务回调（必填） */
}

export default function SSHStatusCard({
  status,
  env,
  loading,
  acting,
  onReloadEnv,
  onRestart,
}: SSHStatusCardProps) {
  const canRestart = Boolean(env?.can_restart);
  return (
    <Card
      size="small"
      loading={loading}
      className="ssh-status-card"
      extra={
        <Space>
          <Button
            icon={<ReloadOutlined />}
            onClick={onReloadEnv}
            loading={loading}
          >
            刷新
          </Button>
          <Popconfirm
            title="重载 SSH 服务？"
            description="已建立的 SSH 连接不会中断"
            onConfirm={() => onRestart("reload")}
            disabled={!canRestart}
          >
            <Button loading={acting} disabled={!canRestart}>
              重载
            </Button>
          </Popconfirm>
          <Popconfirm
            title="重启 SSH 服务？"
            description="重启会短时中断现有会话，请确认存在其他登录途径"
            onConfirm={() => onRestart("restart")}
            disabled={!canRestart}
          >
            <Button danger loading={acting} disabled={!canRestart}>
              重启
            </Button>
          </Popconfirm>
        </Space>
      }
    >
      <Descriptions column={3} size="small">
        <Descriptions.Item label="服务">
          <Tag color={status?.installed ? "blue" : "default"}>
            {status?.service_name || "-"}
          </Tag>
        </Descriptions.Item>
        <Descriptions.Item label="运行状态">
          <Tag color={status?.running ? "green" : "red"}>
            {status?.running ? "运行中" : "未运行"}
          </Tag>
        </Descriptions.Item>
        <Descriptions.Item label="开机自启">
          <Tag color={status?.enabled ? "green" : "default"}>
            {status?.enabled ? "已启用" : "未启用"}
          </Tag>
        </Descriptions.Item>
        <Descriptions.Item label="监听端口">
          {status?.port || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="版本">
          {status?.version || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="运行环境">
          {env?.in_container ? "容器内" : "宿主机"}
          {env?.in_container && env.manage_host ? "（已挂载宿主机）" : ""}
        </Descriptions.Item>
        <Descriptions.Item label="配置文件" span={2}>
          <span className="ssh-mono">{env?.config_path || "-"}</span>
        </Descriptions.Item>
        <Descriptions.Item label="可写">
          <Tag color={env?.can_manage ? "green" : "red"}>
            {env?.can_manage ? "可以" : "只读"}
          </Tag>
        </Descriptions.Item>
      </Descriptions>
    </Card>
  );
}
