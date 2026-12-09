/** CPU / 内存 / 硬盘 使用率卡片（表盘样式） */
import { Col, Row } from "antd";
import type { HostMetrics } from "@/types/system/response";
import MetricCard from "./MetricCard";
import type { MetricGauge } from "./MetricCard";
import { formatPercent, formatSize } from "./duration";

interface Props {
  metrics?: HostMetrics | null; /** 主机指标数据（可选） */
  loading?: boolean; /** 加载中状态（可选） */
  /** CPU 核心数（来自环境信息） */
  cpuCores?: number;
  /** 指标内容是否居中（可选，首页宿主资源用；节点监控抽屉保持左对齐） */
  centered?: boolean;
}

export default function ResourceCards({
  metrics,
  loading,
  cpuCores,
  centered = false,
}: Props) {
  if (loading) {
    return (
      <Row gutter={[16, 16]} className="host-metrics-row">
        {[0, 1, 2].map((i) => (
          <Col xs={12} md={8} key={i}>
            <MetricCard title="加载中" centered={centered} />
          </Col>
        ))}
      </Row>
    );
  }
  const memory = metrics?.memory;
  const swap = metrics?.swap;
  const disk = metrics?.disk_total;
  // 交换分区：仅在宿主机存在 swap 时展示（总量为 0 时后端给 available=false）
  const hasSwap = Boolean(swap?.available && swap.total > 0);
  const memoryGauge: MetricGauge = {
    title: "内存",
    percent: memory?.percent,
    available: memory?.available,
    extra: memory?.available
      ? `${formatSize(memory.used)} / ${formatSize(memory.total)}`
      : undefined,
    extraTip:
      hasSwap && swap
        ? `内存 + 交换分区：交换已用 ${formatSize(swap.used)}，总量 ${formatSize(swap.total)}`
        : undefined,
  };
  const swapGauge: MetricGauge = {
    title: "交换",
    percent: swap?.percent,
    available: swap?.available,
    extra: swap?.available
      ? `${formatSize(swap.used)} / ${formatSize(swap.total)}`
      : undefined,
    extraTip:
      swap?.available && swap.total > 0
        ? `交换分区：已用 ${formatSize(swap.used)}（${formatPercent(swap.percent)}），总量 ${formatSize(swap.total)}`
        : undefined,
  };
  // 有交换分区时内存卡放「内存 + 交换」两个表盘，CPU/磁盘收窄给它让宽；否则三卡均分
  const cpuSpan = hasSwap ? 7 : 8;
  const memorySpan = hasSwap ? 10 : 8;
  const diskSpan = hasSwap ? 7 : 8;
  return (
    <Row gutter={[16, 16]} className="host-metrics-row">
      <Col xs={12} md={cpuSpan}>
        <MetricCard
          title="CPU"
          percent={metrics?.cpu?.percent}
          available={metrics?.cpu?.available}
          extra={cpuCores ? `${cpuCores} 核` : undefined}
          centered={centered}
        />
      </Col>
      <Col xs={hasSwap ? 24 : 12} md={memorySpan}>
        <MetricCard
          gauges={hasSwap && swap ? [memoryGauge, swapGauge] : [memoryGauge]}
          centered={centered}
        />
      </Col>
      <Col xs={12} md={diskSpan}>
        <MetricCard
          title="磁盘"
          percent={disk?.percent}
          available={disk?.available}
          extra={
            disk?.available
              ? `${formatSize(disk.used)} / ${formatSize(disk.total)}`
              : undefined
          }
          centered={centered}
        />
      </Col>
    </Row>
  );
}
