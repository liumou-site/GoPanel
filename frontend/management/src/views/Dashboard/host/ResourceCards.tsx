/** CPU / 内存 / 硬盘 使用率卡片（表盘样式） */
import { Col, Row } from "antd";
import type { HostMetrics } from "@/types/system/response";
import MetricCard from "./MetricCard";
import { formatSize } from "./duration";

interface Props {
  metrics?: HostMetrics | null; /** 主机指标数据（可选） */
  loading?: boolean; /** 加载中状态（可选） */
  /** CPU 核心数（来自环境信息） */
  cpuCores?: number;
}

export default function ResourceCards({ metrics, loading, cpuCores }: Props) {
  if (loading) {
    return (
      <Row gutter={[16, 16]}>
        {[0, 1, 2].map((i) => (
          <Col xs={12} md={8} key={i}>
            <MetricCard title="加载中" />
          </Col>
        ))}
      </Row>
    );
  }
  const memory = metrics?.memory;
  const disk = metrics?.disk_total;
  return (
    <Row gutter={[16, 16]}>
      <Col xs={12} md={8}>
        <MetricCard
          title="CPU"
          percent={metrics?.cpu?.percent}
          available={metrics?.cpu?.available}
          extra={cpuCores ? `${cpuCores} 核` : undefined}
        />
      </Col>
      <Col xs={12} md={8}>
        <MetricCard
          title="内存"
          percent={memory?.percent}
          available={memory?.available}
          extra={
            memory?.available
              ? `${formatSize(memory.used)} / ${formatSize(memory.total)}`
              : undefined
          }
        />
      </Col>
      <Col xs={12} md={8}>
        <MetricCard
          title="磁盘"
          percent={disk?.percent}
          available={disk?.available}
          extra={
            disk?.available
              ? `${formatSize(disk.used)} / ${formatSize(disk.total)}`
              : undefined
          }
        />
      </Col>
    </Row>
  );
}
