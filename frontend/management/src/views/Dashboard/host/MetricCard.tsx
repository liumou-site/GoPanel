/** 单项性能指标卡片（标题 + 表盘 + 附加说明；支持一张卡并排多个表盘，如内存 + 交换分区） */
import type { ReactNode } from "react";
import { Card, Progress, Tooltip } from "antd";
import { formatPercent, usageStatus } from "./duration";

/** 一个表盘指标（表盘 + 标题 + 附加说明） */
export interface MetricGauge {
  title: string; /** 指标名称（必填） */
  percent?: number; /** 指标百分比值 0-100（可选） */
  available?: boolean; /** 指标是否可用（默认 true） */
  unavailableText?: string; /** 指标不可用时的替代文本 */
  extra?: ReactNode; /** 附加说明（文本或多行节点，可选） */
  extraTip?: string; /** 附加说明的悬浮提示（可选） */
}

interface Props extends Omit<MetricGauge, "title"> {
  title?: string; /** 单表盘模式的指标名称 */
  centered?: boolean; /** 内容是否居中（可选，首页宿主资源用；默认左对齐） */
  /** 多表盘模式：一张卡并排展示多个表盘（如内存 + 交换分区）；传入后忽略单表盘字段 */
  gauges?: MetricGauge[];
}

/** GaugeView 单个表盘：表盘 + 标题 + 附加说明 */
function GaugeView({
  title,
  percent,
  available = true,
  unavailableText = "不可用",
  extra,
  extraTip,
}: MetricGauge) {
  const extraNode = extra ? (
    extraTip ? (
      <Tooltip title={extraTip}>
        <div className="host-metric__extra">{extra}</div>
      </Tooltip>
    ) : (
      <div className="host-metric__extra">{extra}</div>
    )
  ) : null;

  return (
    <div className="host-metric__gauge">
      {available ? (
        <Progress
          type="dashboard"
          size={88}
          percent={Math.min(100, Math.max(0, percent ?? 0))}
          status={usageStatus(percent)}
          format={(value) => formatPercent(value)}
        />
      ) : (
        <div className="host-metric__extra">{unavailableText}</div>
      )}
      <div className="host-metric__extra">{title}</div>
      {extraNode}
    </div>
  );
}

export default function MetricCard({
  title,
  gauges,
  centered = false,
  ...single
}: Props) {
  const list: MetricGauge[] = gauges?.length
    ? gauges
    : [{ title: title ?? "", ...single }];
  return (
    <Card
      size="small"
      className={centered ? "host-metric host-metric--center" : "host-metric"}
    >
      <div className={list.length > 1 ? "host-metric__gauges" : undefined}>
        {list.map((gauge) => (
          <GaugeView key={gauge.title} {...gauge} />
        ))}
      </div>
    </Card>
  );
}
