/**
 * CIDR 的掩码运算与网段归属判断。
 *
 * 依赖 `netLiteral.ts` 的字面量判定，不反向依赖。只做字面量级判断，不校验地址
 * 是否可用于主机（网络号 / 广播地址），也不查运营商归属。
 */
import {
  detectFamily,
  expandIPv6,
  isIPv4,
  isIPv6,
  splitCidr,
} from "./netLiteral";

const IPV4_MASK_CACHE = new Map<number, number>();

function ipv4ToInt(value: string): number {
  return value
    .trim()
    .split(".")
    .reduce((acc, part) => (acc << 8) + Number(part), 0);
}

function ipv4Mask(bits: number): number {
  const cached = IPV4_MASK_CACHE.get(bits);
  if (cached !== undefined) return cached;
  // 32 位掩码须用无符号右移，`<<` 在 JS 里会溢出成负数
  const mask = bits === 0 ? 0 : (0xffffffff << (32 - bits)) >>> 0;
  IPV4_MASK_CACHE.set(bits, mask);
  return mask;
}

/** 把 IPv4 地址按前缀长度掩成网络地址（前缀非法时原样返回） */
export function ipv4Network(value: string, bits: number): string {
  if (!isIPv4(value) || bits < 0 || bits > 32) return value.trim();
  const net = (ipv4ToInt(value) & ipv4Mask(bits)) >>> 0;
  return [24, 16, 8, 0].map((shift) => (net >>> shift) & 0xff).join(".");
}

/** IPv4 是否落在 CIDR 网段内（cidr 非法返回 false） */
export function ipv4InCidr(ip: string, cidr: string): boolean {
  const { addr, bits } = splitCidr(cidr);
  if (!isIPv4(ip) || !isIPv4(addr) || bits === null) return false;
  if (bits < 0 || bits > 32) return false;
  const mask = ipv4Mask(bits);
  return (ipv4ToInt(ip) & mask) === (ipv4ToInt(addr) & mask);
}

/** 地址是否在某个 IPv6 网段内（按 16 位组逐段比前缀） */
export function ipv6InCidr(ip: string, cidr: string): boolean {
  const { addr, bits } = splitCidr(cidr);
  if (!isIPv6(ip) || !isIPv6(addr) || bits === null) return false;
  if (bits < 0 || bits > 128) return false;
  const a = expandIPv6(ip);
  const b = expandIPv6(addr);
  const full = Math.floor(bits / 16);
  for (let i = 0; i < full; i++) {
    if (a[i] !== b[i]) return false;
  }
  const rest = bits % 16;
  if (rest === 0) return true;
  // 末组按位比：只保留高位 rest 位
  const mask = (0xffff << (16 - rest)) & 0xffff;
  return (a[full] & mask) === (b[full] & mask);
}

/** 把 IPv6 地址的低位清零到给定前缀长度 */
export function normalizeIPv6Prefix(value: string, bits: number): string {
  if (!isIPv6(value) || bits < 0 || bits > 128) return value.trim();
  const groups = expandIPv6(value);
  const full = Math.floor(bits / 16);
  const rest = bits % 16;
  for (let i = full + (rest ? 1 : 0); i < 8; i++) groups[i] = 0;
  if (rest) groups[full] &= (0xffff << (16 - rest)) & 0xffff;
  return compressIPv6(groups);
}

/** 把 8 个 16 位组合成尽量紧凑的 IPv6 文本（最长连续零段用 `::` 压缩） */
function compressIPv6(groups: number[]): string {
  const hex = groups.map((g) => g.toString(16));
  let bestStart = -1;
  let bestLen = 0;
  let start = -1;
  for (let i = 0; i <= hex.length; i++) {
    if (i < hex.length && groups[i] === 0) {
      if (start < 0) start = i;
    } else if (start >= 0) {
      if (i - start > bestLen) {
        bestLen = i - start;
        bestStart = start;
      }
      start = -1;
    }
  }
  if (bestLen < 2) return hex.join(":");
  const head = hex.slice(0, bestStart).join(":");
  const tail = hex.slice(bestStart + bestLen).join(":");
  return `${head}::${tail}`;
}

/** 任意地址 + 前缀长度拼成 CIDR（地址非法或前缀缺省时返回 null） */
export function toCidr(value: string, bits: number): string | null {
  const family = detectFamily(value);
  if (!family) return null;
  const max = family === "ipv4" ? 32 : 128;
  if (bits < 0 || bits > max) return null;
  return family === "ipv4"
    ? `${ipv4Network(value, bits)}/${bits}`
    : `${normalizeIPv6Prefix(value, bits)}/${bits}`;
}
