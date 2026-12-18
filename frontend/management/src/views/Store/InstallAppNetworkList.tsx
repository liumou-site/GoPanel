/** 安装向导第 2 步（应用自定义网络）：只展示应用注册的网络信息，不展示系统网络。 */
import { Alert, Card, Space, Tag, Typography } from "antd";
import type { StoreNetworkInfo } from "@/types/store/options";

interface GroupedNetwork {
  name: string;
  driver: string;
  subnet: string;
  gateway: string;
  attachAll: boolean;
  services: string[];
}

/** 同一网络在声明中可能按服务展开多条，这里按网络名合并展示。 */
function groupNetworks(rows: StoreNetworkInfo[]): GroupedNetwork[] {
  const map = new Map<string, GroupedNetwork>();
  for (const row of rows) {
    const name = row.name?.trim();
    if (!name) continue;
    const current = map.get(name);
    if (!current) {
      map.set(name, {
        name,
        driver: row.driver || "bridge",
        subnet: row.subnet || "",
        gateway: row.gateway || "",
        attachAll: !!row.attach_all,
        services: row.service ? [row.service] : [],
      });
      continue;
    }
    if (!current.subnet && row.subnet) current.subnet = row.subnet;
    if (!current.gateway && row.gateway) current.gateway = row.gateway;
    if (!current.driver && row.driver) current.driver = row.driver;
    current.attachAll = current.attachAll || !!row.attach_all;
    if (row.service && !current.services.includes(row.service)) {
      current.services.push(row.service);
    }
  }
  return Array.from(map.values());
}

function networkMeta(net: GroupedNetwork): string {
  const parts = [`驱动 ${net.driver}`];
  if (net.subnet) parts.push(`子网 ${net.subnet}`);
  if (net.gateway) parts.push(`网关 ${net.gateway}`);
  else if (net.subnet) parts.push("网关 自动");
  return parts.join(" · ");
}

export default function InstallAppNetworkList({
  networks,
}: {
  networks: StoreNetworkInfo[];
}) {
  const groups = groupNetworks(networks);
  return (
    <Card title="应用自定义网络">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        title="该应用已注册自定义网络"
        description="安装将使用下方应用声明的网络，不会出现或选择系统网络。安装前会先创建网络并校验网段与网关配置。"
      />
      <Space direction="vertical" size={12} style={{ width: "100%" }}>
        {groups.map((net) => (
          <div
            key={net.name}
            style={{
              border: "1px solid rgba(128, 128, 128, 0.28)",
              borderRadius: 8,
              padding: "12px 14px",
            }}
          >
            <Space size={8} wrap>
              <Tag color="blue">应用网络</Tag>
              <Typography.Text strong>{net.name}</Typography.Text>
            </Space>
            <Typography.Paragraph
              type="secondary"
              style={{ margin: "6px 0 4px" }}
            >
              {networkMeta(net)}
            </Typography.Paragraph>
            <Typography.Text type="secondary">
              {net.attachAll
                ? "接入全部服务"
                : net.services.length > 0
                  ? `接入服务：${net.services.join("、")}`
                  : "自动接入应用服务"}
            </Typography.Text>
          </div>
        ))}
      </Space>
      <Alert
        type="warning"
        showIcon
        style={{ marginTop: 16 }}
        title="安装前的网络校验"
        description="网络不存在时自动创建；已存在但网段或网关与声明不一致时，若没有容器引用会删除并重建，若仍有容器引用会阻止安装并提示先移除引用容器。"
      />
    </Card>
  );
}
