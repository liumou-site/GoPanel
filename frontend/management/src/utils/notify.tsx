/** 通知级别展示配置与标签（NotifyBell / 通知中心共用） */
import { Tag } from "antd";
import type { NotifyLevel } from "@/types/notify/response";

/** 级别展示配置（标签颜色 / 文案） */
export const LEVEL_META: Record<NotifyLevel, { color: string; label: string }> =
  {
    info: { color: "processing", label: "信息" },
    warn: { color: "warning", label: "警告" },
    error: { color: "error", label: "错误" },
  };

/** 级别标签（未知级别回退信息） */
export function NotifyLevelTag({ level }: { level: NotifyLevel }) {
  const meta = LEVEL_META[level] ?? { color: "processing", label: "信息" };
  return <Tag color={meta.color}>{meta.label}</Tag>;
}
