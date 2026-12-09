// forward_validate.go 端口转写入参校验与安全预检。
//
// 预检是「源端口不能被搞挂」的第一道防线，全部在落库前完成：
//   - 本机自环（目标就是本机且源=目的端口）：socat 会自己连自己，拒绝；
//   - 重复规则（同协议同源端口已有一条）：端口只能被一个监听者占用，拒绝；
//   - 源端口已被本机其他进程监听：带上占用者拒绝——事前一问，胜过配上之后
//     「端口没反应」再回头排查。
package firewall

import (
	"fmt"
	"net"
	"strings"

	firewalldata "cnb.cool/liumou178/GoPanel/internal/model/firewall"
)

// validateForwardOption 校验新增转发入参（协议/端口/地址/网卡的基本合法性）。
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
	if ip := strings.TrimSpace(opt.DstIP); strings.Compare(ip, ``) != 0 && net.ParseIP(ip) == nil {
		return ErrInvalidInput
	}
	// 入口网卡仅允许常见接口名字符
	if !validIface(opt.InIface) {
		return ErrInvalidInput
	}
	return nil
}

// precheckForward 落库前的安全预检（重复规则 / 自环 / 源端口占用）。
func (s *ForwardService) precheckForward(m *firewalldata.PortForwardRecord) error {
	if dstIsLocal(m.DstIP) && strings.Compare(strings.TrimSpace(m.SrcPort), strings.TrimSpace(m.DstPort)) == 0 {
		return fmt.Errorf(`%w: 目标就是本机且源端口与目标端口相同，socat 会形成自环`, ErrInvalidInput)
	}
	existing, err := s.repoLocked().GetBySrcPort(m.Protocol, m.SrcPort)
	if err != nil {
		return err
	}
	if existing != nil {
		return fmt.Errorf(`%w: 源端口 %s/%s 已有一条转发规则`, ErrPortInUse, m.Protocol, m.SrcPort)
	}
	if occupant := srcPortOccupant(m.Protocol, m.SrcPort); strings.Compare(occupant, ``) != 0 {
		return fmt.Errorf(`%w: %s/%s 正被 %s 监听，请先释放该端口或更换源端口`,
			ErrPortInUse, m.Protocol, m.SrcPort, occupant)
	}
	return nil
}

// dstIsLocal 目标是否本机（空 / 回环 / 本机网卡地址）。
//
// 只做空与回环的判定：本机网卡 IP 由 socat 转发同样可达（目标地址就是
// 本机），按「其他服务器」展示不影响功能，且省掉一次 hostname -I 探测。
func dstIsLocal(dstIP string) bool {
	ip := strings.TrimSpace(dstIP)
	if strings.Compare(ip, ``) == 0 || strings.Compare(ip, `127.0.0.1`) == 0 || strings.Compare(ip, `::1`) == 0 || strings.Compare(ip, `localhost`) == 0 {
		return true
	}
	if parsed := net.ParseIP(ip); parsed != nil {
		return parsed.IsLoopback()
	}
	return false
}

// isSinglePort 是否为单个合法端口（不接受范围）。
func isSinglePort(port string) bool {
	v, ok := parsePort(strings.TrimSpace(port))
	return ok && v >= 1
}

// validIface 校验网卡名（空合法，允许字母数字与 . _ - : @）。
func validIface(iface string) bool {
	iface = strings.TrimSpace(iface)
	if strings.Compare(iface, ``) == 0 {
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
