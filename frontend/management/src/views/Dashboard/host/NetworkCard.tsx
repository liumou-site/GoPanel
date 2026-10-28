/** 网络卡片：实时上下行网速（WS 推送）+ 累计流量 + 网卡地址 */
import { Card, Col, Row, Space, Tag, Typography } from "antd";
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
  return (
    <Card
      title="网络"
      size="small"
      loading={loading}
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
