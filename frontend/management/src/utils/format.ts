import dayjs from "dayjs";

/**
 * 后端时间戳统一为 Unix 秒；dayjs 只接受毫秒数，直接传入秒会渲染成 1970 年初。
 * 小于 1e12 的数值按秒换算（毫秒时间戳必然 >= 1e12，即 2001-09 以后）。
 */
function toDayjs(value: string | number | Date): dayjs.Dayjs {
  if (typeof value === "number" && value < 1e12) {
    return dayjs(value * 1000);
  }
  return dayjs(value);
}

export function formatDateTime(
  value?: string | number | Date | null,
  format = "YYYY-MM-DD HH:mm:ss",
): string {
  if (!value) return "-";
  const d = toDayjs(value);
  return d.isValid() ? d.format(format) : "-";
}

export function formatDate(
  value?: string | number | Date | null,
  format = "YYYY-MM-DD",
): string {
  return formatDateTime(value, format);
}

/** 相对时间：刚刚 / N 分钟前 / N 小时前 / N 天前 / 超过 30 天显示具体日期 */
export function formatRelativeTime(
  value?: string | number | Date | null,
): string {
  if (!value) return "";
  const d = toDayjs(value);
  if (!d.isValid()) return "";
  const seconds = dayjs().diff(d, "second");
  if (seconds < 60) return "刚刚";
  if (seconds < 3600) return `${Math.floor(seconds / 60)} 分钟前`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} 小时前`;
  if (seconds < 86400 * 30) return `${Math.floor(seconds / 86400)} 天前`;
  return d.format("YYYY-MM-DD");
}

/** 时长：距今的已持续时间，形如「96 天 12 小时」「3 小时 20 分钟」「5 分钟」 */
export function formatDuration(value?: string | number | Date | null): string {
  if (!value) return "-";
  const d = toDayjs(value);
  if (!d.isValid()) return "-";
  let seconds = Math.max(0, dayjs().diff(d, "second"));
  const days = Math.floor(seconds / 86400);
  seconds -= days * 86400;
  const hours = Math.floor(seconds / 3600);
  seconds -= hours * 3600;
  const minutes = Math.floor(seconds / 60);
  if (days > 0) return hours > 0 ? `${days} 天 ${hours} 小时` : `${days} 天`;
  if (hours > 0)
    return minutes > 0 ? `${hours} 小时 ${minutes} 分钟` : `${hours} 小时`;
  return `${Math.max(1, minutes)} 分钟`;
}

/**
 * 任务耗时：两个 Unix 秒时间戳之间的差值。
 * 已结束任务传结束时间，执行中的任务传当前时间。
 */
export function formatTaskDuration(start?: number, end?: number): string {
  if (!start || !end) return "-";
  const total = Math.max(0, Math.floor(end) - Math.floor(start));
  if (total < 60) return `${total} 秒`;
  const days = Math.floor(total / 86400);
  const hours = Math.floor((total % 86400) / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = total % 60;
  if (days > 0) return hours > 0 ? `${days} 天 ${hours} 小时` : `${days} 天`;
  if (hours > 0)
    return minutes > 0 ? `${hours} 小时 ${minutes} 分钟` : `${hours} 小时`;
  return seconds > 0 ? `${minutes} 分 ${seconds} 秒` : `${minutes} 分钟`;
}

export function formatBytes(bytes?: number): string {
  if (bytes === undefined || bytes === null) return "-";
  if (bytes === 0) return "0 B";
  const k = 1024;
  const sizes = ["B", "KB", "MB", "GB", "TB"];
  const i = Math.floor(Math.log(bytes) / Math.log(k));
  return `${parseFloat((bytes / Math.pow(k, i)).toFixed(2))} ${sizes[i]}`;
}

export function truncate(text: string, maxLen = 50): string {
  if (!text) return "";
  return text.length > maxLen ? text.slice(0, maxLen) + "..." : text;
}

export function downloadBlob(blob: Blob, filename: string) {
  const url = window.URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  window.URL.revokeObjectURL(url);
}
