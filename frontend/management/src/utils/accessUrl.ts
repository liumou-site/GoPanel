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

/**
 * 拼装网站管理站点的访问 URL。
 *  - 四层代理（tcp_udp）没有 HTTP 地址，返回 null 不跳转；
 *  - 协议：ssl_enabled=on 或 protocol=https → https，否则 http（与 nginx 渲染判定一致）；
 *  - 主机：站点域名优先（多域名取第一个），无域名时回退访问地址 / 当前页面主机；
 *  - 端口：默认端口（http 80 / https 443）省略，其余拼 :端口；
 *  - 路径：path 补前导 /。
 */
export function buildProxyVisitUrl(
  proxy: {
    type: string;
    domain: string;
    path: string;
    listen_port: number;
    protocol: string;
    ssl_enabled: string;
  },
  baseAddress: string,
): string | null {
  if (proxy.type === "tcp_udp") return null;
  const port = Number(proxy.listen_port);
  if (!/^\d+$/.test(String(port)) || port <= 0 || port > 65535) return null;

  const secure = proxy.ssl_enabled === "on" || proxy.protocol === "https";
  const scheme = secure ? "https" : "http";

  const firstDomain = (proxy.domain || "")
    .split(/[,;\s]+/)
    .map((d) => d.trim())
    .find(Boolean);
  let host = firstDomain ? firstDomain.replace(/^https?:\/\//i, "") : "";
  if (!host) {
    let base = String(baseAddress || "").trim();
    if (!base && typeof window !== "undefined") {
      base = window.location.hostname;
    }
    if (!base) return null;
    if (!/^https?:\/\//i.test(base)) base = `http://${base}`;
    try {
      host = new URL(base).hostname;
    } catch {
      return null;
    }
  }
  if (host.includes(":") && !host.startsWith("[")) host = `[${host}]`;

  const defaultPort = secure ? 443 : 80;
  const authority = port === defaultPort ? host : `${host}:${port}`;
  const rawPath = (proxy.path || "").trim();
  const path = rawPath
    ? rawPath.startsWith("/")
      ? rawPath
      : `/${rawPath}`
    : "";
  return `${scheme}://${authority}${path}`;
}
