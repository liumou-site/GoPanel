/** 时间与容量格式化（仪表盘宿主机信息专用） */

/** 秒数格式化为「x 天 x 小时 / x 小时 x 分 / x 分」 */
export function formatDuration(seconds?: number): string {
  if (!seconds || seconds <= 0) return "-";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (days > 0) return `${days} 天 ${hours} 小时`;
  if (hours > 0) return `${hours} 小时 ${minutes} 分`;
  return `${minutes} 分`;
}

/** 字节格式化（大数值取整，小数值保留一位小数） */
export function formatSize(bytes?: number): string {
  if (bytes === undefined || bytes === null || bytes <= 0) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB", "PB"];
  let value = bytes;
  let index = 0;
  while (value >= 1024 && index < units.length - 1) {
    value /= 1024;
    index += 1;
  }
  return `${value >= 100 ? Math.round(value) : value.toFixed(1)} ${units[index]}`;
}

/** Unix 秒格式化为本地时间文本 */
export function formatUnixTime(seconds?: number): string {
  if (!seconds || seconds <= 0) return "-";
  return new Date(seconds * 1000).toLocaleString("zh-CN");
}

/** 百分比展示（保留两位小数并去掉多余的 0） */
export function formatPercent(value?: number): string {
  if (value === undefined || value === null) return "-";
  return `${parseFloat(value.toFixed(2))}%`;
}

/** 使用率对应的进度条状态色（>90 危险、>75 警告、其余正常） */
export function usageStatus(
  percent?: number,
): "exception" | "active" | "normal" {
  if (percent === undefined || percent === null) return "normal";
  if (percent >= 90) return "exception";
  if (percent >= 75) return "active";
  return "normal";
}
