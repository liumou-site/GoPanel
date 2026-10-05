/** DNS 账号连接状态小工具（表格列与设置卡片共用） */

/** 将 Unix 秒格式化为本地时间文本（0/空返回「未检测」） */
export function formatCheckedAt(seconds: number): string {
  if (!seconds) return "未检测";
  const d = new Date(seconds * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(
    d.getHours(),
  )}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}
