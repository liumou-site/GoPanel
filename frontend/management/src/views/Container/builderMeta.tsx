/** Docker 构建器状态标签 */
import { Tag } from "antd";

const STATUS_TEXT: Record<string, string> = {
  running: "运行中",
  inactive: "未启动",
  stopped: "未启动",
  error: "异常",
  unknown: "未知",
};

export function BuilderStatusTag({ status }: { status: string }) {
  const key = (status || "").toLowerCase();
  const color =
    key === "running"
      ? "green"
      : key === "error"
        ? "red"
        : key === "inactive" || key === "stopped" || key === "unknown"
          ? "default"
          : "blue";
  return <Tag color={color}>{STATUS_TEXT[key] ?? (status || "-")}</Tag>;
}
