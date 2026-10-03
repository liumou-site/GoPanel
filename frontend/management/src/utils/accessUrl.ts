/**
 * 访问地址拼接：把「系统设置 → 访问地址」与端口组合成完整访问 URL。
 *
 * 规则：
 *  - 访问地址只取「协议 + 主机名」，自带端口（面板监听端口）不参与拼接；
 *  - 未配置访问地址时回退当前页面所在主机（协议沿用页面协议）；
 *  - 端口非法（非数字）返回 null，调用方渲染普通文本；
 *  - 按端口访问类型拼接协议：
 *      tcp / udp → 数据库、DNS 等非 Web 端口，返回 null 不跳转；
 *      http  → 一律 http://<主机>:<端口>；
 *      https → 一律 https://<主机>:<端口>。
 */

/** 端口的访问类型：http / https（Web 端口可跳转），tcp / udp（非 Web 端口不跳转） */
export type StorePortType = "http" | "https" | "tcp" | "udp";

/** 拼接应用端口访问地址；不可跳转（tcp / udp / 非法端口）时返回 null */
export function buildPortAccessURL(
  baseAddress: string,
  port: number | string,
  type: StorePortType = "http",
): string | null {
  const portStr = String(port).trim();
  if (!/^\d+$/.test(portStr)) {
    return null;
  }
  if (type === "tcp" || type === "udp") {
    return null;
  }
  let base = String(baseAddress || "").trim();
  if (!base && typeof window !== "undefined") {
    // 未配置访问地址：用当前页面主机名兜底（去掉面板自身端口）
    base = `${window.location.protocol}//${window.location.hostname}`;
  }
  if (!base) {
    return null;
  }
  if (!/^https?:\/\//i.test(base)) {
    base = `http://${base}`;
  }
  try {
    const u = new URL(base);
    let host = u.hostname;
    if (host.includes(":") && !host.startsWith("[")) {
      host = `[${host}]`; // IPv6 补方括号
    }
    // 协议由端口访问类型决定：Web 端口声明的是应用自身服务的协议，
    // 与面板访问地址的协议无关（直连 IP:端口 部署同样正确）。
    const scheme = type === "https" ? "https" : "http";
    return `${scheme}://${host}:${portStr}`;
  } catch {
    return null;
  }
}
