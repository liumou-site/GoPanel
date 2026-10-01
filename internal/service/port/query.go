package port

import (
	"strconv"
	"strings"
)

// Filter 按条件过滤端口列表
func Filter(list []*ListeningPort, q *Query) []*ListeningPort {
	if q == nil {
		return list
	}
	protocol := strings.ToLower(strings.TrimSpace(q.Protocol))
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	if protocol == `` && keyword == `` {
		return list
	}
	out := make([]*ListeningPort, 0, len(list))
	for _, item := range list {
		if item == nil {
			continue
		}
		if protocol != `` && strings.ToLower(item.Protocol) != protocol {
			continue
		}
		if keyword != `` && !matchKeyword(item, keyword) {
			continue
		}
		out = append(out, item)
	}
	return out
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
