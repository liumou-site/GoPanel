/**
 * 子网语义：默认位宽、归一化、网关取值 —— 创建网络表单的取值来源。
 *
 * 默认位宽与后端 `internal/service/container/network_spec.go` 的 `defaultSubnetBits`
 * 保持一致：IPv4 取 24（一段小网，够用且不易与局域网段撞车），IPv6 取 64
 * （Docker 与各家云默认的整段）。网关取网段内第一个可用地址，同样是 Docker
 * 自己分配网关时的取法。
 */
import {
  ipv4Network,
  ipv6InCidr,
  ipv4InCidr,
  normalizeIPv6Prefix,
  toCidr,
} from "./netCidr";
import { detectFamily, splitCidr } from "./netLiteral";

/** 省略位宽时的默认前缀长度：IPv4 /24、IPv6 /64 */
export function defaultSubnetBits(family: "ipv4" | "ipv6"): number {
  return family === "ipv6" ? 64 : 24;
}

/**
 * 解析用户输入的子网，缺前缀长度时按默认位宽补全。
 *
 * `172.30.0.0` → `172.30.0.0/24`；`fd00:abcd::` → `fd00:abcd::/64`；
 * 带位宽的 `172.30.5.9/16` 会掩成 `172.30.0.0/16`，与服务端一致。
 */
export function normalizeSubnet(value: string | undefined): string | null {
  const { addr, bits } = splitCidr(value ?? "");
  const family = detectFamily(addr);
  if (!family) return null;
  return toCidr(addr, bits ?? defaultSubnetBits(family));
}

/**
 * 依据子网推导网关：取网段内第一个可用地址。
 *
 * IPv4 用 `.1`（`172.30.0.0/24` → `172.30.0.1`）；IPv6 用 `::1`
 * （`fd00:abcd::/64` → `fd00:abcd::1`）。
 */
export function gatewayForSubnet(subnet: string): string | null {
  const { addr, bits } = splitCidr(subnet);
  const family = detectFamily(addr);
  if (!family || bits === null) return null;
  if (family === "ipv4") {
    const net = ipv4Network(addr, bits);
    const parts = net.split(".").map(Number);
    // 前缀 ≥ 31 时整段就是一个地址，没有可分给网关的位置
    if (bits >= 31 || parts[3] >= 255) return null;
    parts[3] += 1;
    return parts.join(".");
  }
  // 前缀 ≥ 127 时同样没有网关位
  if (bits >= 127) return null;
  return `${normalizeIPv6Prefix(addr, bits)}1`;
}

/** 地址是否落在网段内（按地址族分派；网段非法返回 false） */
export function addrInCidr(ip: string, cidr: string): boolean {
  return detectFamily(ip) === "ipv6"
    ? ipv6InCidr(ip, cidr)
    : ipv4InCidr(ip, cidr);
}

/** 网关与子网地址族是否一致（任一方非法时按通过处理，交由其他规则报错） */
export function sameFamily(gateway: string, subnet: string): boolean {
  const family = detectFamily(gateway);
  return !family || family === detectFamily(subnet);
}

/** 本字段协议下的归一化网段；子网为空、非法或属于另一协议时返回 null */
export function familySubnet(
  subnet: string | undefined,
  family: "ipv4" | "ipv6",
): string | null {
  if (detectFamily(subnet) !== family) return null;
  return normalizeSubnet(subnet);
}
