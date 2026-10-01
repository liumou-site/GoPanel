/** 网络流量与网卡地址卡片 */
import { Card, Col, Row } from "antd";
import type { HostMetrics, HostEnvironment } from "@/types/system/response";
import InfoItem from "./InfoItem";
import { formatSize } from "./duration";

interface Props {
  env?: HostEnvironment | null; /** 主机环境信息（含网卡地址，可选） */
  metrics?: HostMetrics | null; /** 主机指标数据（含网络流量，可选） */
  loading?: boolean; /** 加载中状态（可选） */
}

export default function NetworkCard({ env, metrics, loading }: Props) {
  const ips = env?.local_ips ?? [];
  return (
    <Card title="网络" size="small" loading={loading}>
      <Row gutter={[8, 0]}>
        <Col xs={24} md={12}>
          <InfoItem
            label="累计接收"
            value={formatSize(metrics?.net_received)}
          />
          <InfoItem label="累计发送" value={formatSize(metrics?.net_sent)} />
        </Col>
        <Col xs={24} md={12}>
          {ips.length === 0 ? (
            <InfoItem label="本机地址" value="-" />
          ) : (
            ips.map((ip) => (
              <InfoItem
                key={`${ip.nic}-${ip.address}`}
                label={ip.nic}
                value={ip.address}
              />
            ))
          )}
        </Col>
      </Row>
    </Card>
  );
}
