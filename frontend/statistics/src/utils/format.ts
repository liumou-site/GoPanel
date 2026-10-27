/** 统计站展示用格式化 */

/** 千分位数字（0 显示 0） */
export function formatNumber(value?: number | null): string {
  if (!value || value < 0) return "0";
  return value.toLocaleString("zh-CN");
}

/** Unix 秒 → 「YYYY-MM-DD HH:mm」（0 / 空返回空串） */
export function formatDateTime(value?: number | null): string {
  if (!value) return "";
  const date = new Date(value * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return (
    `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())} ` +
    `${pad(date.getHours())}:${pad(date.getMinutes())}`
  );
}

/** 版本类型展示名（稳定版 / 测试版 / 开发版） */
export function channelLabel(channel?: string): string {
  switch ((channel || "").toLowerCase()) {
    case "stable":
      return "稳定版";
    case "beta":
      return "测试版";
    case "dev":
      return "开发版";
    default:
      return channel || "未知";
  }
}

/** 架构展示名（amd64 → x86_64、arm64 保持） */
export function archLabel(arch?: string): string {
  switch ((arch || "").toLowerCase()) {
    case "amd64":
      return "x86_64";
    case "386":
      return "x86";
    case "arm64":
      return "ARM64";
    case "arm":
      return "ARMv7";
    default:
      return arch || "未知";
  }
}
