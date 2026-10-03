/**
 * 访问地址拼接：把「系统设置 → 访问地址」与端口组合成完整访问 URL。
 *
 * 规则：
 *  - 访问地址只取「协议 + 主机名」，自带端口（面板监听端口）不参与拼接；
 *  - 未配置访问地址时回退当前页面所在主机（协议沿用页面协议）；
 *  - 端口非法（非数字）返回 null，调用方渲染普通文本。
 */

/** 拼接应用端口访问地址；端口非法返回 null */
export function buildPortAccessURL(
  baseAddress: string,
  port: number | string,
): string | null {
  const portStr = String(port).trim();
  if (!/^\d+$/.test(portStr)) {
    return null;
  }
  let base = String(baseAddress || "").trim();
  if (!base && typeof window !== "undefined") {
    // 未配置访问地址：用当前页面协议与主机名兜底（去掉面板自身端口）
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
    return `${u.protocol}//${host}:${portStr}`;
  } catch {
    return null;
  }
}
