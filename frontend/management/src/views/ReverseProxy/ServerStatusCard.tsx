/** 网站服务状态卡片（自 ReverseProxy/index.tsx 拆分） */
import { Alert, Card, Select, Space, Tag } from "antd";
import { SettingOutlined } from "@ant-design/icons";
import type { ProxyServerStatusResult } from "@/types/manager/network/response";

/** 服务类型展示映射 */
const serverMeta: Record<string, { label: string; color: string }> = {
  nginx: { label: "NGINX", color: "green" },
  openresty: { label: "OpenResty", color: "purple" },
  caddy: { label: "Caddy", color: "blue" },
};

/** 服务展示顺序 */
const serverOrder = ["nginx", "openresty", "caddy"] as const;

interface Props {
  status: ProxyServerStatusResult | null; /** 网站服务状态数据（必填） */
  settingDefault: boolean; /** 正在设置默认服务状态（必填） */
  onSetDefault: (server: string) => void; /** 设置默认服务回调（必填） */
}

export default function ServerStatusCard({
  status,
  settingDefault,
  onSetDefault,
}: Props) {
  const svc = status?.services;
  const defaultServer = status?.default || "";

  if (!svc) return null;
  const runningServers = serverOrder.filter((name) => svc[name]?.running);
  const bothRunning = runningServers.length >= 2;
  const noneRunning = runningServers.length === 0;

  return (
    <Card style={{ marginBottom: 16 }} size="small">
      <Space size={16} wrap>
        <span style={{ opacity: 0.75 }}>当前服务：</span>
        {defaultServer ? (
          <Tag color={serverMeta[defaultServer]?.color || "blue"}>
            {serverMeta[defaultServer]?.label || defaultServer}
            {status?.auto ? "（自动检测）" : ""}
          </Tag>
        ) : (
          <Tag color="orange">未设置</Tag>
        )}
        {serverOrder.map((name) => (
          <span key={name} style={{ opacity: 0.75 }}>
            {serverMeta[name].label}：
            <Tag color={svc[name]?.installed ? "green" : "default"}>
              {svc[name]?.running
                ? "运行中"
                : svc[name]?.installed
                  ? "已安装"
                  : "未安装"}
            </Tag>
          </span>
        ))}
        <span style={{ display: "inline-flex", alignItems: "center" }}>
          <SettingOutlined style={{ marginRight: 6, opacity: 0.6 }} />
          <Select
            size="small"
            style={{ width: 140 }}
            value={defaultServer || undefined}
            placeholder={bothRunning ? "选择默认服务" : "自动检测"}
            loading={settingDefault}
            onChange={onSetDefault}
            options={[
              { value: "nginx", label: "NGINX" },
              { value: "openresty", label: "OpenResty" },
              { value: "caddy", label: "Caddy" },
              { value: "", label: "自动检测" },
            ]}
          />
        </span>
      </Space>
      {bothRunning && !defaultServer && (
        <Alert
          type="warning"
          showIcon
          style={{ marginTop: 12 }}
          message="检测到多个网站服务均已安装并运行，请在右侧设置中选择默认服务"
        />
      )}
      {noneRunning && (
        <Alert
          type="info"
          showIcon
          style={{ marginTop: 12 }}
          message="未检测到运行中的网站服务（NGINX / OpenResty / Caddy），配置预览与导出仍可使用"
        />
      )}
    </Card>
  );
}
