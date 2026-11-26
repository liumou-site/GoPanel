/**
 * 网络地址字面量的判定：IPv4 / IPv6 是否合法、属于哪个协议族。
 *
 * 只做「这一个字符串是不是合法地址」，不涉及网段归属与网关推导 —— 那部分在
 * `netCidr.ts`。与后端 `internal/service/container/network_spec.go` 口径一致：
 * 这里能拦下的输入，服务端必然也拒绝。
 */

/** 单个 IPv4 段：0-255，且不允许前导零（避免 010 被当成八进制解读） */
const IPV4_OCTET = /^(0|[1-9]\d{0,2})$/;

/** IPv4 字面量判定：四段 0-255 */
export function isIPv4(value: string | undefined): boolean {
  const parts = (value ?? "").trim().split(".");
  return (
    parts.length === 4 &&
    parts.every((p) => IPV4_OCTET.test(p) && Number(p) <= 255)
  );
}

/** IPv6 字面量判定：整段或 `::` 压缩形式，末段允许 IPv4 内嵌写法 */
export function isIPv6(value: string | undefined): boolean {
  const text = (value ?? "").trim();
  if (!text.includes(":")) return false;
  // `::` 最多出现一次，且不能超过地址总长
  if (text.split("::").length > 2) return false;

  const [head, tail] = text.split("::");
  const groups = (part: string) => (part ? part.split(":") : []);
  const headGroups = groups(head ?? "");
  const tailGroups = groups(tail ?? "");

  // 末段允许 IPv4 内嵌（如 ::ffff:192.168.0.1）：占两个 16 位组
  const isHextet = (g: string) => /^[0-9a-fA-F]{1,4}$/.test(g);
  let ipv4Tail = false;
  const all = [...headGroups, ...tailGroups];
  if (all.length > 0 && all[all.length - 1].includes(".")) {
    if (!isIPv4(all[all.length - 1])) return false;
    ipv4Tail = true;
    all.pop();
  }
  if (!all.every(isHextet)) return false;

  const count = all.length + (ipv4Tail ? 2 : 0);
  // 有 `::` 时可省略至少一组，未压缩时必须写满 8 组
  return text.includes("::") ? count <= 7 : count === 8;
}

/** 拆分 CIDR 为地址与前缀长度（缺 `/` 时前缀为 null） */
export function splitCidr(value: string): {
  addr: string;
  bits: number | null;
} {
  const text = (value ?? "").trim();
  const idx = text.lastIndexOf("/");
  if (idx < 0) return { addr: text, bits: null };
  const bits = text.slice(idx + 1).trim();
  return {
    addr: text.slice(0, idx).trim(),
    bits: /^\d+$/.test(bits) ? Number(bits) : null,
  };
}

/** IPv6 展开成 8 个 16 位组（含 IPv4 内嵌写法），非法地址返回全 0 */
export function expandIPv6(value: string): number[] {
  if (!isIPv6(value)) return Array.from({ length: 8 }, () => 0);
  const [head, tail] = value.trim().split("::");
  const parse = (part: string) =>
    (part ? part.split(":") : []).flatMap<number>((g) => {
      if (!g.includes(".")) return [parseInt(g, 16)];
      // IPv4 内嵌写法占两个 16 位组
      const [a, b] = g.split(".").map(Number);
      return [(a << 8) + b, 0].slice(0, 2);
    });
  const headGroups = parse(head ?? "");
  const tailGroups = parse(tail ?? "");
  const missing = 8 - headGroups.length - tailGroups.length;
  return [
    ...headGroups,
    ...Array.from({ length: Math.max(0, missing) }, () => 0),
    ...tailGroups,
  ];
}

/** 地址字面量属于哪个协议族；非法或空返回 null（CIDR 只看地址部分） */
export function detectFamily(
  value: string | undefined,
): "ipv4" | "ipv6" | null {
  const { addr } = splitCidr(value ?? "");
  if (!addr.includes(":")) {
    // 不含冒号的先按 IPv4 试；`1.2.3.4.5` 这类会被 isIPv4 否掉
    return isIPv4(addr) ? "ipv4" : null;
  }
  return isIPv6(addr) ? "ipv6" : null;
}
