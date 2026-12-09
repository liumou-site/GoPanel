package firewall

import (
	"errors"
	"net"
	"strconv"
	"strings"
)

// ErrInvalidInput 入参不合法
var ErrInvalidInput = errors.New(`入参不合法`)

// ValidPort 校验端口或端口范围合法性：
// 支持 80、8000-8100 两种形式，端口范围 1~65535。
func ValidPort(port string) bool {
	port = strings.TrimSpace(port)
	if strings.Compare(port, ``) == 0 {
		return false
	}
	parts := strings.SplitN(port, `-`, 2)
	if len(parts) == 2 {
		if len(parts) < 2 {
			return false
		}
		start, ok := parsePort(parts[0])
		if !ok {
			return false
		}
		end, ok := parsePort(parts[1])
		if !ok {
			return false
		}
		return start <= end
	}
	if len(parts) == 0 {
		return false
	}
	_, ok := parsePort(parts[0])
	return ok
}

// parsePort 解析单个端口号（1~65535）
func parsePort(s string) (int, bool) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || v < 1 || v > 65535 {
		return 0, false
	}
	return v, true
}

// ValidAddress 校验 IP 或 CIDR（允许为空）
func ValidAddress(addr string) bool {
	addr = strings.TrimSpace(addr)
	if strings.Compare(addr, ``) == 0 {
		return true
	}
	if strings.Contains(addr, `/`) {
		_, _, err := net.ParseCIDR(addr)
		return err == nil
	}
	return net.ParseIP(addr) != nil
}
