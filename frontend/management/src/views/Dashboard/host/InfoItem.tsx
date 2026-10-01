/** 环境信息条目：标签 + 值（值过长时自动换行） */
import type { ReactNode } from "react";
import { Tooltip } from "antd";

export interface InfoItemProps {
  label: string; /** 条目标签（必填） */
  value?: ReactNode; /** 条目值（可选，空则显示 "-"） */
  /** 悬浮提示（如完整网卡地址列表） */
  tip?: string;
}

export default function InfoItem({ label, value, tip }: InfoItemProps) {
  const content =
    value === undefined || value === null || value === "" ? "-" : value;
  const node = (
    <div className="host-info-item">
      <span className="host-info-item__label">{label}</span>
      <span className="host-info-item__value">{content}</span>
    </div>
  );
  return tip ? <Tooltip title={tip}>{node}</Tooltip> : node;
}
