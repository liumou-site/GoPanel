/** 证书签发通道与 DNS 账号证书渠道的匹配规则（前后端同一口径）。 */

/** 账号渠道是否走标准 ACME（官方 CA / 自定义网关）。 */
export function isStandardCertificateChannel(channel?: string): boolean {
  const value = (channel || "acme").trim().toLowerCase();
  return value === "acme" || value === "custom_acme";
}

/** 按账号绑定的证书渠道过滤可用 CA：厂商渠道只配同厂商 CA，标准协议只配官方/自定义 CA。 */
export function filterCAsForAccount<T extends { provider?: string }>(
  cas: T[],
  certProvider?: string,
): T[] {
  const channel = (certProvider || "acme").trim().toLowerCase();
  if (isStandardCertificateChannel(channel)) {
    return cas.filter((item) => !item.provider);
  }
  return cas.filter(
    (item) => (item.provider || "").trim().toLowerCase() === channel,
  );
}
