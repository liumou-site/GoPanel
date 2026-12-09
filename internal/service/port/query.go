package port

import (
	"strconv"
	"strings"
)

// Filter 按条件过滤端口列表（多条件 AND 组合，字段留空表示不限制）
func Filter(list []*ListeningPort, q *Query) []*ListeningPort {
	if q == nil {
		return list
	}
	protocol := strings.ToLower(strings.TrimSpace(q.Protocol))
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	expose := strings.ToLower(strings.TrimSpace(q.Expose))
	firewall := strings.ToLower(strings.TrimSpace(q.Firewall))
	user := strings.TrimSpace(q.User)
	if strings.Compare(protocol, ``) == 0 && strings.Compare(keyword, ``) == 0 && strings.Compare(expose, ``) == 0 && strings.Compare(firewall, ``) == 0 && strings.Compare(user, ``) == 0 {
		return list
	}
	out := make([]*ListeningPort, 0, len(list))
	for _, item := range list {
		if item == nil {
			continue
		}
		if strings.Compare(protocol, ``) != 0 && !strings.EqualFold(item.Protocol, protocol) {
			continue
		}
		if strings.Compare(expose, ``) != 0 && !matchExpose(item, expose) {
			continue
		}
		if strings.Compare(firewall, ``) != 0 && !matchFirewall(item, firewall) {
			continue
		}
		if strings.Compare(user, ``) != 0 && !matchUser(item, user) {
			continue
		}
		if strings.Compare(keyword, ``) != 0 && !matchKeyword(item, keyword) {
			continue
		}
		out = append(out, item)
	}
	return out
}

// matchExpose 暴露筛选：exposed=对外暴露（0.0.0.0 / ::）/ local=仅本机
func matchExpose(item *ListeningPort, expose string) bool {
	switch expose {
	case `exposed`:
		return item.Expose
	case `local`:
		return !item.Expose
	}
	return true
}

// matchFirewall 放行状态筛选：ok / unprotected 为聚合值（是否已放行），
// 其余按具体状态精确匹配（allowed / denied / unknown / disabled / none）
func matchFirewall(item *ListeningPort, firewall string) bool {
	switch firewall {
	case `ok`:
		return item.FirewallOK
	case `unprotected`:
		return !item.FirewallOK
	case fwAllowed, fwDenied, fwUnknown, fwDisabled, fwNone:
		return strings.Compare(item.Firewall, firewall) == 0
	}
	return true
}

// matchUser 用户筛选：unowned=未关联到进程，其余按用户名精确匹配（忽略大小写）
func matchUser(item *ListeningPort, user string) bool {
	if strings.EqualFold(user, `unowned`) {
		return item.PID == 0
	}
	return strings.EqualFold(item.User, user)
}

// matchKeyword 关键字匹配（端口 / 地址 / 协议 / 进程名 / 路径 / 用户）
func matchKeyword(item *ListeningPort, keyword string) bool {
	fields := []string{
		strconv.Itoa(item.Port),
		item.Address,
		item.Protocol,
		item.Process,
		item.Path,
		item.Cmdline,
		item.User,
		item.Firewall,
	}
	for _, field := range fields {
		if strings.Contains(strings.ToLower(field), keyword) {
			return true
		}
	}
	return false
}

// Summarize 汇总端口信息
func Summarize(list []*ListeningPort) *Summary {
	s := &Summary{Protocols: map[string]int{}}
	for _, item := range list {
		if item == nil {
			continue
		}
		s.Total++
		s.Protocols[item.Protocol]++
		switch Protocol(item.Protocol) {
		case ProtocolTCP:
			s.TCP++
		case ProtocolUDP:
			s.UDP++
		}
		if item.Expose {
			s.Expose++
		}
		if item.PID == 0 {
			s.Unowned++
		}
		if item.FirewallOK {
			s.Protected++
		} else if item.Expose {
			s.Uncovered++
		}
	}
	return s
}
