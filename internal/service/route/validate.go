// validate.go 路由写操作的入参校验（纯函数）。
//
// 校验在命令下发前完成：内核会拒绝非法路由，但错误信息对用户不友好，
// 且非法入参进入持久化配置后会留下「每次开机都失败一行」的污染。
package route

import (
	"fmt"
	"net"
	"strconv"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
)

// normalizeDestination 校验并归一化目标网段/主机地址。
func normalizeDestination(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.Compare(s, ``) == 0 {
		return ``, fmt.Errorf(`%w: 目标网段不能为空`, ErrInvalidInput)
	}
	if strings.Compare(s, `default`) == 0 {
		return s, nil
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return s, nil
	}
	if ip := net.ParseIP(s); ip != nil {
		return s, nil
	}
	return ``, fmt.Errorf(`%w: 目标网段 %q 需为 CIDR（如 10.0.0.0/8）或 IP`, ErrInvalidInput, s)
}

// normalizeGateway 校验并归一化网关地址（允许为空）。
func normalizeGateway(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.Compare(s, ``) == 0 {
		return ``, nil
	}
	if net.ParseIP(s) == nil {
		return ``, fmt.Errorf(`%w: 网关 %q 不是合法 IP`, ErrInvalidInput, s)
	}
	return s, nil
}

// normalizeTableName 校验并归一化表名（允许数字表号与自定义表名）。
func normalizeTableName(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.Compare(s, ``) == 0 {
		return routedata.TableMain, nil
	}
	if strings.Compare(s, routedata.TableLocal) == 0 {
		return ``, fmt.Errorf(`%w: local 表由内核维护，不允许写入`, ErrInvalidInput)
	}
	if isValidTableName(s) {
		return s, nil
	}
	return ``, fmt.Errorf(`%w: 路由表 %q 不合法（支持 main/default 或 1~252 的表号 / 自定义表名）`, ErrInvalidInput, s)
}

// isValidTableName 表名/表号合法性：纯数字取 1~252（0/253/254/255 为内核保留），
// 其余按内核的字符集规则（字母/数字/下划线/连字符，长度 ≤15）。
func isValidTableName(s string) bool {
	if n, err := strconv.Atoi(s); err == nil {
		return n >= 1 && n <= 252
	}
	if len(s) > 15 || strings.HasPrefix(s, `-`) {
		return false
	}
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

// normalizeDevice 校验出口网卡名（允许为空，交由内核按网关推算）。
func normalizeDevice(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if strings.Compare(s, ``) == 0 {
		return ``, nil
	}
	if !isValidDeviceName(s) {
		return ``, fmt.Errorf(`%w: 网卡名 %q 不合法`, ErrInvalidInput, s)
	}
	return s, nil
}

// isValidDeviceName 网卡名合法性（Linux IFNAMSIZ 限制：≤15 字符）。
//
// 内核只禁止 / 与空白（以及 . 与 ..），并不要求字母开头 —— eth0 / enp3s0 /
// wlan0 里数字遍地都是，早期按「字母开头」判会把最常见的网卡名全拒掉。
func isValidDeviceName(s string) bool {
	if strings.Compare(s, ``) == 0 || len(s) > 15 || strings.Compare(s, `.`) == 0 || strings.Compare(s, `..`) == 0 {
		return false
	}
	return !strings.ContainsAny(s, "/ \t\n")
}

// normalizeMetric 度量值校验。
func normalizeMetric(metric int) (int, error) {
	if metric < 0 || metric > 1<<31-1 {
		return 0, fmt.Errorf(`%w: 度量值需为 0~2147483647`, ErrInvalidInput)
	}
	return metric, nil
}

// validateCreate 校验新增静态路由入参（并归一化到请求体）。
func validateCreate(req *routedata.CreateRequest) error {
	destination, err := normalizeDestination(req.Destination)
	if err != nil {
		return err
	}
	gateway, err := normalizeGateway(req.Gateway)
	if err != nil {
		return err
	}
	table, err := normalizeTableName(req.Table)
	if err != nil {
		return err
	}
	device, err := normalizeDevice(req.Device)
	if err != nil {
		return err
	}
	metric, err := normalizeMetric(req.Metric)
	if err != nil {
		return err
	}
	if strings.Compare(gateway, ``) == 0 && strings.Compare(device, ``) == 0 {
		return fmt.Errorf(`%w: 网关与出口网卡至少填写一项`, ErrInvalidInput)
	}
	if strings.Compare(gateway, ``) == 0 && strings.HasPrefix(destination, `default`) {
		return fmt.Errorf(`%w: 默认路由必须指定网关`, ErrInvalidInput)
	}
	if err := checkFamilyMatch(req.Family, gateway, destination); err != nil {
		return err
	}
	req.Destination = destination
	req.Gateway = gateway
	req.Table = table
	req.Device = device
	req.Metric = metric
	req.Family = normalizeFamily(req.Family)
	req.Remark = strings.TrimSpace(req.Remark)
	return nil
}

// checkFamilyMatch 地址族与地址串是否自洽（IPv6 请求里塞 IPv4 网关是最常见的误操作）。
func checkFamilyMatch(family, gateway, destination string) error {
	want6 := strings.Compare(normalizeFamily(family), `ipv6`) == 0
	for _, s := range []string{gateway, destination} {
		if strings.Compare(s, ``) == 0 || strings.Compare(s, `default`) == 0 {
			continue
		}
		parts := strings.SplitN(s, `/`, 2)
		if len(parts) == 0 {
			continue
		}
		ip := net.ParseIP(strings.TrimSpace(parts[0]))
		if ip == nil {
			continue
		}
		is6 := ip.To4() == nil
		if is6 != want6 {
			return fmt.Errorf(`%w: %q 与地址族 %s 不匹配`, ErrInvalidInput, s, normalizeFamily(family))
		}
	}
	return nil
}

// validateDelete 校验删除静态路由入参。
func validateDelete(req *routedata.DeleteRequest) error {
	destination, err := normalizeDestination(req.Destination)
	if err != nil {
		return err
	}
	gateway, err := normalizeGateway(req.Gateway)
	if err != nil {
		return err
	}
	table, err := normalizeTableName(req.Table)
	if err != nil {
		return err
	}
	device, err := normalizeDevice(req.Device)
	if err != nil {
		return err
	}
	req.Destination = destination
	req.Gateway = gateway
	req.Table = table
	req.Device = device
	req.Family = normalizeFamily(req.Family)
	return nil
}
