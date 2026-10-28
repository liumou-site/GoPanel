/** 时间与容量格式化（仪表盘宿主机信息专用） */

/**
 * 把后端下发的时长基数换算为「当前」时长：基数 + 自适应基准到现在的秒数。
 *
 * 开机时长 / 面板运行时长是时间派生值，后端只在采集时刻给出快照；
 * 前端拿到后按本地时钟走秒，即可做到秒级平滑递增，不必依赖推送频率。
 *
 * @param baseSeconds 采集时刻的时长（秒）
 * @param sampledAt   采集时刻（Unix 毫秒），作为自适应基准
 * @param nowMs       当前时刻（Unix 毫秒）
 */
export function liveDuration(
  baseSeconds: number | undefined,
  sampledAt: number | undefined,
  nowMs: number,
): number | undefined {
  if (baseSeconds === undefined || baseSeconds === null) return undefined;
  if (!sampledAt) return baseSeconds;
  const drift = Math.max(0, Math.floor((nowMs - sampledAt) / 1000));
  return baseSeconds + drift;
}

/** 秒数格式化为「x 天 x 小时 / x 小时 x 分 / x 分 x 秒」 */
export function formatDuration(seconds?: number): string {
  if (!seconds || seconds <= 0) return "-";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const secs = Math.floor(seconds % 60);
  if (days > 0) return `${days} 天 ${hours} 小时`;
  if (hours > 0) return `${hours} 小时 ${minutes} 分`;
  // 一小时内展示到秒：运行时长本身是秒级派生值，走秒才看得出「实时」
  if (minutes > 0) return `${minutes} 分 ${secs} 秒`;
  return `${secs} 秒`;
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

/**
 * 速率格式化（字节/秒 → 「x MB/s」）。
 *
 * 与 formatSize 分开：速率恒有单位且不该把 0 显示成「-」（静默的网卡就是 0 B/s，
 * 不是「没有数据」）；小数位只保留到有信息量的那一档，避免 1 秒一帧跳来跳去。
 */
export function formatSpeed(bytesPerSecond?: number): string {
  if (bytesPerSecond === undefined || bytesPerSecond === null) return "-";
  const value = Math.max(0, bytesPerSecond);
  if (value < 1024) return `${Math.round(value)} B/s`;
  const units = ["KB/s", "MB/s", "GB/s", "TB/s"];
  let scaled = value / 1024;
  let index = 0;
  while (scaled >= 1024 && index < units.length - 1) {
    scaled /= 1024;
    index += 1;
  }
  return `${scaled >= 100 ? Math.round(scaled) : scaled.toFixed(1)} ${units[index]}`;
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
