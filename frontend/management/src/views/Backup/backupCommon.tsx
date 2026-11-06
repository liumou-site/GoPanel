/**
 * 备份中心共享展示工具：类型 / 状态标签、时间与大小格式化。
 */
import { Tag, Tooltip } from "antd";
import type { BackupRecord } from "@/types/backup/response";

/** 目标类型中文名 */
export const TARGET_NAMES: Record<string, string> = {
  app: "应用",
  database: "数据库",
  directory: "目录",
};

/** 目标类型标签配色 */
const TARGET_COLORS: Record<string, string> = {
  app: "blue",
  database: "purple",
  directory: "cyan",
};

/** 目标类型标签 */
export function TargetTag({ type }: { type: string }) {
  return (
    <Tag color={TARGET_COLORS[type] || "default"}>
      {TARGET_NAMES[type] || type}
    </Tag>
  );
}

/** 记录状态标签（悬浮展示失败原因） */
export function RecordStatusTag({ record }: { record: BackupRecord }) {
  const map: Record<string, { color: string; text: string }> = {
    waiting: { color: "default", text: "等待" },
    running: { color: "processing", text: "执行中" },
    success: { color: "success", text: "成功" },
    failed: { color: "error", text: "失败" },
  };
  const view = map[record.status] || { color: "default", text: record.status };
  const tag = <Tag color={view.color}>{view.text}</Tag>;
  if (record.status === "failed" && record.message) {
    return <Tooltip title={record.message}>{tag}</Tooltip>;
  }
  return tag;
}

/** 字节数人性化 */
export function humanSize(n: number): string {
  if (!n) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let value = n;
  let i = 0;
  while (value >= 1024 && i < units.length - 1) {
    value /= 1024;
    i++;
  }
  return `${value.toFixed(i === 0 ? 0 : 1)} ${units[i]}`;
}

/** Unix 秒 → 时间文本（0 回退 —） */
export function fmtTime(unix: number): string {
  if (!unix) return "—";
  return new Date(unix * 1000).toLocaleString("zh-CN", { hour12: false });
}
