/** Docker 详情抽屉公用小工具（状态配色 / 时间格式化） */
import { formatDateTime } from "@/utils/format";

/** 容器状态标签配色（running 绿 / paused 橙 / exited 红） */
export const stateColor = (state: string) =>
  state === "running"
    ? "green"
    : state === "paused"
      ? "orange"
      : state === "exited"
        ? "red"
        : "default";

/** Docker 返回的时间串：RFC3339 原样交给 dayjs；零值（0001-01-01）与空串显示 "-" */
export const detailTime = (value?: string): string => {
  if (!value || value.startsWith("0001-01-01")) return "-";
  return formatDateTime(value);
};

/** 字节数格式化为人类可读大小（B/KB/MB/GB/TB） */
export const formatBytes = (bytes: number): string => {
  if (!bytes) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = bytes;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v < 10 && i > 0 ? 1 : 0)} ${units[i]}`;
};
