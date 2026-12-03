/** 证书域名 / 解析值格式化工具：纯函数，便于独立理解和复用。 */
import type { CertificateDomainRow } from "@/types/certificate/request";

/** 域名规范化：去首尾空白、末尾点、转小写，并去掉可能的通配符前缀。 */
export function normalizeZone(raw: string): string {
  return raw.trim().replace(/^\*\./, "").replace(/\.$/, "").toLowerCase();
}

/** 解析值规范化：空值视为根域名 @；允许直接输入完整域名或 *.域名。 */
export function normalizeRecord(raw: string, zone: string): string {
  const text = raw.trim().replace(/\.$/, "");
  if (!text || text === "@") return "@";
  if (text === "*") return "*";
  const suffix = `.${zone}`.toLowerCase();
  if (text.toLowerCase() === zone.toLowerCase()) return "@";
  if (text.toLowerCase().endsWith(suffix)) {
    const prefix = text.slice(0, -suffix.length);
    return prefix === "*" ? "*" : prefix || "@";
  }
  return text;
}

/** 把「域名 + 解析值」拼成证书实际申请域名（www + example.com → www.example.com）。 */
export function buildCertificateDomains(
  rows?: CertificateDomainRow[],
): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const row of rows || []) {
    const zone = normalizeZone(row.zone || "");
    const record = normalizeRecord(row.record || "", zone);
    if (!zone || !record) continue;
    const domain =
      record === "@"
        ? zone
        : record === "*"
          ? `*.${zone}`
          : `${record}.${zone}`;
    const clean = domain.replace(/\.$/, "").toLowerCase();
    if (!seen.has(clean)) {
      seen.add(clean);
      out.push(clean);
    }
  }
  return out;
}

/** 由既有证书域名反推「域名 + 解析值」行，优先匹配账号下的 zone。 */
export function rowsFromDomains(
  zones: string[],
  domains: string[],
): CertificateDomainRow[] {
  const ordered = [...zones].sort((a, b) => b.length - a.length);
  const rows: CertificateDomainRow[] = [];
  const seen = new Set<string>();
  for (const raw of domains) {
    const domain = raw.trim().replace(/\.$/, "").toLowerCase();
    if (!domain) continue;
    const wildcard = domain.startsWith(`*.`);
    const base = wildcard ? domain.slice(2) : domain;
    const zone = ordered.find(
      (candidate) => base === candidate || base.endsWith(`.${candidate}`),
    );
    let record = `@`;
    let owner = base;
    if (zone) {
      owner = zone;
      record = wildcard
        ? `*`
        : base === zone
          ? `@`
          : base.slice(0, -(zone.length + 1));
    } else if (wildcard) {
      record = `*`;
    }
    // 未匹配到账号 zone（历史证书）：保留完整域名，作为自定义 zone 展示。
    const row = { zone: owner, record };
    const key = `${row.zone}|${row.record}`;
    if (!seen.has(key)) {
      seen.add(key);
      rows.push(row);
    }
  }
  return rows;
}
