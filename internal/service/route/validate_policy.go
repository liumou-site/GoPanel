// validate_policy.go 策略路由（ip rule）入参校验。
package route

import (
	"errors"
	"fmt"
	"net"
	"strings"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
)

// 策略路由优先级允许范围（0 与 32766/32767 被内核占用，不可用）。
const (
	minPriority = 1
	maxPriority = 32765
)

// validatePolicyCreate 校验新增策略路由入参。
func validatePolicyCreate(req *routedata.PolicyCreateRequest) error {
	if err := validatePriority(req.Priority); err != nil {
		return err
	}
	table, err := normalizeTableName(req.Table)
	if err != nil {
		return err
	}
	from, err := normalizeCidrOrAll(req.From, `源地址`)
	if err != nil {
		return err
	}
	to, err := normalizeCidrOrAll(req.To, `目标地址`)
	if err != nil {
		return err
	}
	if strings.Compare(from, `all`) == 0 && strings.Compare(to, `all`) == 0 && strings.Compare(strings.TrimSpace(req.FwMark), ``) == 0 {
		return fmt.Errorf(`%w: 源地址、目标地址、防火墙标记至少填写一项`, ErrInvalidInput)
	}
	req.Family = normalizeFamily(req.Family)
	req.Table = table
	req.From = from
	req.To = to
	req.FwMark = strings.TrimSpace(req.FwMark)
	return nil
}

// validatePolicyDelete 校验删除策略路由入参。
func validatePolicyDelete(req *routedata.PolicyDeleteRequest) error {
	if err := validatePriority(req.Priority); err != nil {
		return err
	}
	table, err := normalizeTableName(req.Table)
	if err != nil {
		return err
	}
	from, err := normalizeCidrOrAll(req.From, `源地址`)
	if err != nil {
		return err
	}
	to, err := normalizeCidrOrAll(req.To, `目标地址`)
	if err != nil {
		return err
	}
	req.Family = normalizeFamily(req.Family)
	req.Table = table
	req.From = from
	req.To = to
	req.FwMark = strings.TrimSpace(req.FwMark)
	return nil
}

// validatePriority 策略优先级校验（0 与 32766/32767 为内核占用）。
func validatePriority(priority int) error {
	if priority == 0 {
		return nil // 0 = 由服务层自动取一个空档
	}
	if priority < minPriority || priority > maxPriority {
		return fmt.Errorf(`%w: 优先级需为 %d~%d`, ErrInvalidInput, minPriority, maxPriority)
	}
	return nil
}

// normalizeCidrOrAll 归一化 CIDR / IP / 留空（留空 = all）。
func normalizeCidrOrAll(raw, label string) (string, error) {
	s := strings.TrimSpace(raw)
	switch s {
	case ``, `all`:
		return `all`, nil
	}
	if _, _, err := net.ParseCIDR(s); err == nil {
		return s, nil
	}
	if ip := net.ParseIP(s); ip != nil {
		return s, nil
	}
	return ``, fmt.Errorf(`%w: %s %q 需为 CIDR（如 192.168.1.0/24）或 IP`, ErrInvalidInput, label, s)
}

// IsInvalidInput 便于 handler 判断是否为入参类错误。
func IsInvalidInput(err error) bool { return errors.Is(err, ErrInvalidInput) }
