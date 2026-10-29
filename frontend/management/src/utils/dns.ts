/** DNS 记录工具：完整域名拼接（与后端 model/dnslink.FullDomainOf 同规则） */

import type { DNSRecordItem } from "@/types/dns/response";

/** 完整域名：优先后端 full_domain，缺省时用 host + domain 兜底（@ 或空主机记录即域名本身） */
export function fullDomainOf(r: DNSRecordItem): string {
  if (r.full_domain) {
    return r.full_domain;
  }
  const domain = trimDots(r.domain || "");
  if (!domain) {
    return "";
  }
  const host = trimDots(r.host || "");
  if (!host || host === "@") {
    return domain;
  }
  return host === domain || host.endsWith(`.${domain}`)
    ? host
    : `${host}.${domain}`;
}

/** 去首尾空白 + 小写 + 去尾部多余点 */
function trimDots(v: string): string {
  return v.trim().toLowerCase().replace(/\.+$/, "");
}
