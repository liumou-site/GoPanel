/** 单个服务的生命周期操作按钮组（二次确认 + 自启开关） */

import type { ReactNode } from "react";
import { Button, Popconfirm, Space, Tooltip } from "antd";
import {
  PauseCircleOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SyncOutlined,
} from "@ant-design/icons";
import type { ServiceAction, ServiceStatus } from "@/types/services/response";

interface ServiceActionsProps {
  status: ServiceStatus; /** 服务状态信息（必填） */
  busy: boolean; /** 操作执行中状态（必填） */
  onRun: (
    action: ServiceAction,
    label: string,
  ) => void; /** 执行服务操作回调（必填） */
}

/** 未安装服务无可用操作 */
function NotInstalled() {
  return (
    <Tooltip title="未安装的服务无法操作">
      <Button size="small" disabled>
        暂无可用操作
      </Button>
    </Tooltip>
  );
}

/** 容器形态不在本页执行 systemd 操作 */
function ContainerManaged() {
  return (
    <Tooltip title="容器实例的启停、自启与重建由容器管理负责">
      <Button size="small" disabled>
        容器实例请在容器管理操作
      </Button>
    </Tooltip>
  );
}

export default function ServiceActions({
  status,
  busy,
  onRun,
}: ServiceActionsProps) {
  if (!status.installed) return <NotInstalled />;
  if (status.run_mode === "docker") return <ContainerManaged />;

  const items: {
    key: ServiceAction; /** 服务操作类型标识 */
    label: string; /** 操作显示名称 */
    icon: ReactNode; /** 操作按钮图标 */
    danger?: boolean; /** 是否为危险操作（可选） */
  }[] = [];
  if (!status.running) {
    items.push({ key: "start", label: "启动", icon: <PlayCircleOutlined /> });
  } else {
    items.push({
      key: "stop",
      label: "停止",
      icon: <PauseCircleOutlined />,
      danger: true,
    });
    items.push({ key: "reload", label: "重载配置", icon: <SyncOutlined /> });
  }
  items.push({ key: "restart", label: "重启", icon: <ReloadOutlined /> });

  return (
    <Space size={4} wrap>
      {items.map((it) => (
        <Popconfirm
          key={it.key}
          title={`确认${it.label} ${status.display_name}？`}
          description={`将执行 systemctl ${it.key} ${status.unit}`}
          okText={it.label}
          cancelText="取消"
          okButtonProps={{ danger: it.danger }}
          onConfirm={() => onRun(it.key, it.label)}
        >
          <Button size="small" danger={it.danger} loading={busy}>
            {it.icon}
            {it.label}
          </Button>
        </Popconfirm>
      ))}
      {status.enabled ? (
        <Popconfirm
          title={`确认关闭 ${status.display_name} 开机自启？`}
          okText="关闭自启"
          cancelText="取消"
          onConfirm={() => onRun("disable", "关闭自启")}
        >
          <Button size="small" loading={busy}>
            关闭自启
          </Button>
        </Popconfirm>
      ) : (
        <Popconfirm
          title={`确认开启 ${status.display_name} 开机自启？`}
          okText="开启自启"
          cancelText="取消"
          onConfirm={() => onRun("enable", "开启自启")}
        >
          <Button size="small" type="primary" ghost loading={busy}>
            开启自启
          </Button>
        </Popconfirm>
      )}
    </Space>
  );
}
