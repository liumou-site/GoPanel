/** 防火墙实现与运行环境状态卡片（含启停/重启操作） */

import { Button, Card, Descriptions, Popconfirm, Space, Tag } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import type {
  FirewallEnvironment,
  FirewallPermission,
  FirewallStatus,
} from "@/types/firewall/response";

interface FirewallStatusCardProps {
  status: FirewallStatus | null; /** 防火墙运行状态（必填） */
  env: FirewallEnvironment | null; /** 防火墙运行环境信息（必填） */
  permission: FirewallPermission | null; /** 权限检测结果（必填） */
  loading: boolean; /** 加载中状态（必填） */
  acting: boolean; /** 启停/重启操作进行中（必填） */
  manageable: boolean; /** 当前环境是否可管理防火墙（必填） */
  onReload: () => void; /** 刷新状态回调（必填） */
  onAct: (
    action: "enable" | "disable" | "restart",
  ) => void; /** 执行操作回调（必填） */
}

export default function FirewallStatusCard({
  status,
  env,
  permission,
  loading,
  acting,
  manageable,
  onReload,
  onAct,
}: FirewallStatusCardProps) {
  return (
    <Card
      size="small"
      loading={loading}
      className="fw-status-card"
      extra={
        <Space>
          <Button
            icon={<ReloadOutlined />}
            onClick={onReload}
            loading={loading}
          >
            刷新
          </Button>
          {status?.enabled ? (
            <Popconfirm
              title="关闭防火墙？"
              description="关闭后规则将全部失效，主机端口将完全暴露"
              onConfirm={() => onAct("disable")}
            >
              <Button danger loading={acting} disabled={!manageable}>
                关闭
              </Button>
            </Popconfirm>
          ) : (
            <Button
              type="primary"
              loading={acting}
              disabled={!manageable}
              onClick={() => onAct("enable")}
            >
              开启
            </Button>
          )}
          <Button
            loading={acting}
            disabled={!manageable}
            onClick={() => onAct("restart")}
          >
            重启
          </Button>
        </Space>
      }
    >
      <Descriptions column={3} size="small">
        <Descriptions.Item label="防火墙实现">
          {status?.available ? (
            <Tag color="blue">{status.backend}</Tag>
          ) : (
            <Tag>未检测到</Tag>
          )}
        </Descriptions.Item>
        <Descriptions.Item label="运行状态">
          <Tag color={status?.enabled ? "green" : "red"}>
            {status?.enabled ? "已启用" : "未启用"}
          </Tag>
        </Descriptions.Item>
        <Descriptions.Item label="版本">
          {status?.version || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="主机名">
          {env?.hostname || "-"}
        </Descriptions.Item>
        <Descriptions.Item label="运行环境">
          {env?.in_container ? "容器内" : "宿主机"}
          {env?.in_container
            ? env.manage_host
              ? env.host_kernel
                ? "（共享宿主机命名空间）"
                : "（经 nsenter 管理宿主机）"
              : "（仅容器自身）"
            : "（直接管理本机）"}
        </Descriptions.Item>
        <Descriptions.Item label="管理宿主机">
          <Tag color={env?.manage_host ? "green" : "default"}>
            {env?.manage_host ? "可以" : "否"}
          </Tag>
        </Descriptions.Item>
        <Descriptions.Item label="权限">
          {permission ? (
            <Tag color={permission.can_write ? "green" : "orange"}>
              {permission.can_write
                ? "可读写"
                : permission.can_read
                  ? "只读"
                  : "无权限"}
            </Tag>
          ) : (
            "-"
          )}
        </Descriptions.Item>
        {permission && !permission.can_write && (
          <Descriptions.Item label="权限说明" span={3}>
            {permission.reason}
            {permission.hint ? `（${permission.hint}）` : ""}
          </Descriptions.Item>
        )}
        <Descriptions.Item label="环境探测" span={3}>
          {status?.detected || "-"}
        </Descriptions.Item>
        {status?.message && (
          <Descriptions.Item label="提示" span={3}>
            {status.message}
          </Descriptions.Item>
        )}
      </Descriptions>
    </Card>
  );
}
