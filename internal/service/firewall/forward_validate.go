// forward_validate.go 端口转写入参校验。
package firewall

import (
	"net"
	"strings"

	firewalldata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/firewall"
)

// validateForwardOption 校验新增转发入参。
func validateForwardOption(opt *firewalldata.PortForwardOption) error {
	if opt == nil {
		return ErrInvalidInput
	}
	// 协议仅支持 tcp / udp
	switch Protocol(strings.ToLower(strings.TrimSpace(opt.Protocol))) {
	case ProtocolTCP, ProtocolUDP:
	default:
		return ErrInvalidInput
	}
	// 源端口 / 目标端口均为单个端口
	if !isSinglePort(opt.SrcPort) || !isSinglePort(opt.DstPort) {
		return ErrInvalidInput
	}
	// 目标地址：空（本机）或单个 IP（不接受 CIDR）
	if ip := strings.TrimSpace(opt.DstIP); ip != `` && net.ParseIP(ip) == nil {
		return ErrInvalidInput
	}
	// 入口网卡仅允许常见接口名字符
	if !validIface(opt.InIface) {
		return ErrInvalidInput
	}
	return nil
}

// isSinglePort 是否为单个合法端口（不接受范围）。
func isSinglePort(port string) bool {
	v, ok := parsePort(strings.TrimSpace(port))
	return ok && v >= 1
}

// validIface 校验网卡名（空合法，允许字母数字与 . _ - : @）。
func validIface(iface string) bool {
	iface = strings.TrimSpace(iface)
	if iface == `` {
		return true
	}
	for _, r := range iface {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-' || r == ':' || r == '@':
		default:
			return false
		}
	}
	return true
}
