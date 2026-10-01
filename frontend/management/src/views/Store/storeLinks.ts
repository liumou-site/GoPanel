/**
 * 商店外部链接工具：项目地址归一化 + 新窗口打开。
 *
 * app.toml 里的 homepage / repository 由应用方自由填写，常见「漏写协议」的写法
 * （如 `github.com/owner/repo`）。直接放进 href 会被当成站内相对路径，
 * 点击后跑到面板自己的路由下（404）；这里统一补全协议，再交给浏览器新窗口打开。
 */

/** 已带协议（http / https / mailto / // 等）时原样返回，否则补 https:// */
export function normalizeExternalURL(raw: string): string {
  const url = (raw || "").trim();
  if (!url) {
    return "";
  }
  if (/^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(url) || url.startsWith("//")) {
    return url;
  }
  return `https://${url}`;
}

/** 新窗口打开外部地址；无有效地址时返回 false，由调用方决定是否提示 */
export function openExternalURL(raw: string): boolean {
  const url = normalizeExternalURL(raw);
  if (!url) {
    return false;
  }
  window.open(url, "_blank", "noopener,noreferrer");
  return true;
}
