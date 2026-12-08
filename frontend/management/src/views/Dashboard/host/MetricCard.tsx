/** 单项性能指标卡片（标题 + 进度条 + 附加说明） */
import type { ReactNode } from "react";
import { Card, Progress, Tooltip } from "antd";
import { formatPercent, usageStatus } from "./duration";

interface Props {
  title: string; /** 指标名称（必填） */
  percent?: number; /** 指标百分比值 0-100（可选） */
  /** 指标不可用时的替代文本 */
  unavailableText?: string;
  available?: boolean; /** 指标是否可用（默认 true） */
  extra?: ReactNode; /** 附加说明（文本或多行节点，可选） */
  extraTip?: string; /** 附加说明的悬浮提示（可选） */
  centered?: boolean; /** 内容是否居中（可选，首页宿主资源用；默认左对齐） */
}

export default function MetricCard({
  title,
  percent,
  available = true,
  unavailableText = "不可用",
  extra,
  extraTip,
  centered = false,
}: Props) {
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
    <Card
      size="small"
      className={centered ? "host-metric host-metric--center" : "host-metric"}
    >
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
    </Card>
  );
}
