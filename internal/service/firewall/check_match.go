// check_match.go 规则匹配范围的判定：谁覆盖了谁。
//
// 影子规则（永不生效）靠的就是这套判定：协议 / 端口 / 地址逐项比较包含关系，
// 与体检编排（check.go）分开，便于单独覆盖边界用例。
package firewall

import (
	"net"
	"strings"
)

// coversAddress 地址的包含判断：空表示任意地址（覆盖一切）。
func coversAddress(a, b string) bool {
	if strings.Compare(a, ``) == 0 {
		return true
	}
	if strings.Compare(a, b) == 0 {
		return true
	}
	aNet := toCIDR(a)
	bNet := toCIDR(b)
	if aNet == nil || bNet == nil {
		return false
	}
	// a 的网段更宽（掩码更短）且完整包住 b 的首末地址，才算覆盖
	aOnes, aBits := aNet.Mask.Size()
	bOnes, bBits := bNet.Mask.Size()
	if aBits != bBits || aOnes > bOnes {
		return false
	}
	return aNet.Contains(bNet.IP) && aNet.Contains(lastIP(bNet))
}

// toCIDR 把 IP 或 CIDR 统一成网段（IP 视为 /32 或 /128）。
func toCIDR(addr string) *net.IPNet {
	if strings.Compare(addr, ``) == 0 {
		return nil
	}
	if _, ipNet, err := net.ParseCIDR(addr); err == nil {
		return ipNet
	}
	ip := net.ParseIP(addr)
	if ip == nil {
		return nil
	}
	bits := 32
	if ip.To4() == nil {
		bits = 128
	}
	return &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)}
}

// lastIP 返回网段的最后一个地址。
func lastIP(n *net.IPNet) net.IP {
	ip := n.IP.Mask(n.Mask)
	out := make(net.IP, len(ip))
	copy(out, ip)
	for i := range out {
		out[i] |= ^n.Mask[i]
	}
	return out
}
