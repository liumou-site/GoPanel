/** 网络卡片：实时上下行网速（WS 推送）+ 累计流量 + 网卡地址 */
import { useMemo, useState } from "react";
import { Card, Col, Row, Space, Switch, Tag, Typography } from "antd";
import { ArrowDownOutlined, ArrowUpOutlined } from "@ant-design/icons";
import type { HostMetrics, HostEnvironment } from "@/types/system/response";
import InfoItem from "./InfoItem";
import { formatSize, formatSpeed } from "./duration";

interface Props {
  env?: HostEnvironment | null; /** 主机环境信息（含网卡地址，可选） */
  metrics?: HostMetrics | null; /** 主机指标数据（含实时网速，可选） */
  loading?: boolean; /** 加载中状态（可选） */
  /** 实时通道状态：streaming 时网速随推送刷新 */
  streaming?: boolean;
}

export default function NetworkCard({
  env,
  metrics,
  loading,
  streaming,
}: Props) {
  const ips = env?.local_ips ?? [];
  // 虚拟网卡（docker / 网桥 / VPN 隧道）默认不展示：宿主机上几十个 veth 会把
  // 卡片撑成流水账，真正有意义的「本机地址」是物理口的 IP
  const [showVirtual, setShowVirtual] = useState(false);
  const { physical, virtual } = useMemo(
    () => ({
      physical: ips.filter((ip) => !ip.virtual),
      virtual: ips.filter((ip) => ip.virtual),
    }),
    [ips],
  );
  const shown = showVirtual ? ips : physical;
  const virtualGrouped = useMemo(() => {
    // 虚拟网卡按网卡名去重计数展示（同一 veth 对往往没有独立 IPv4，聚合更紧凑）
    const names = new Map<string, number>();
    for (const ip of virtual) names.set(ip.nic, (names.get(ip.nic) ?? 0) + 1);
    return [...names.entries()];
  }, [virtual]);

  return (
    <Card
      title="网络"
      size="small"
      loading={loading}
      className="dashboard-pair-card"
      extra={streaming ? <Tag color="green">实时</Tag> : <Tag>推送中断</Tag>}
    >
      <Row gutter={[8, 8]}>
        <Col xs={24} md={12}>
          <Space size={16} align="start">
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                <ArrowDownOutlined /> 下载
              </Typography.Text>
              <div className="net-speed">{formatSpeed(metrics?.net_down)}</div>
            </div>
            <div>
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                <ArrowUpOutlined /> 上传
              </Typography.Text>
              <div className="net-speed">{formatSpeed(metrics?.net_up)}</div>
            </div>
          </Space>
        </Col>
        <Col xs={24} md={12}>
          <InfoItem
            label="累计接收"
            value={formatSize(metrics?.net_received)}
          />
          <InfoItem label="累计发送" value={formatSize(metrics?.net_sent)} />
        </Col>
        <Col xs={24}>
          {shown.length === 0 ? (
            <InfoItem label="本机地址" value="-" />
          ) : (
            <Row gutter={[8, 0]} className="dashboard-net-ips">
              {shown.map((ip) => (
                <Col xs={24} md={12} key={`${ip.nic}-${ip.address}`}>
                  <InfoItem label={ip.nic} value={ip.address} />
                </Col>
              ))}
            </Row>
          )}
          {virtual.length > 0 && (
            <div style={{ marginTop: 8 }}>
              <Space size={8} align="center">
                <Typography.Text
                  type="secondary"
                  style={{ fontSize: 12, whiteSpace: "nowrap" }}
                >
                  虚拟网卡（{virtualGrouped.length}）
                  {showVirtual ? "" : "：默认隐藏 docker / 隧道等地址"}
                </Typography.Text>
                <Switch
                  size="small"
                  checked={showVirtual}
                  onChange={setShowVirtual}
                  aria-label="显示虚拟网卡"
                />
              </Space>
              {showVirtual && (
                <div
                  style={{
                    marginTop: 6,
                    display: "flex",
                    flexWrap: "wrap",
                    gap: 4,
                  }}
                >
                  {virtualGrouped.map(([nic, n]) => (
                    <Tag key={nic} style={{ marginInlineEnd: 0 }}>
                      {nic}
                      {n > 1 ? ` ×${n}` : ""}
                    </Tag>
                  ))}
                </div>
              )}
            </div>
          )}
        </Col>
      </Row>
    </Card>
  );
}
