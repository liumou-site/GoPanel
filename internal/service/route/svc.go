// Package route 系统路由管理服务。
//
// 面板以二进制形式运行在宿主机上，直接读写内核路由表（经 iproute2）：
//   - 只读：当前路由表、策略路由、网卡与默认出口；
//   - 可写：静态路由（主表 / 自定义表）与策略路由的新增删除；
//   - 可持久化：静态路由与策略路由写入 systemd-networkd 配置，重启后不丢（见 persist.go）。
//
// 与「防火墙」「端口转发」的边界：本域只管选路（route / rule），
// 不做 NAT 改包（那是端口转发），也不做包过滤（那是防火墙）。
package route

import (
	"strings"
	"sync"

	routedata "cnb.cool/liumou178/GoPanel/internal/model/route"
)

// Service 路由管理服务（单例使用，见 Svc）。
type Service struct {
	mu     sync.Mutex // 串行化读写（内核路由表是全局资源）
	runner *Runner    // 命令执行器（惰性创建）
}

// Svc 路由管理服务单例
var Svc = &Service{}

// runnerLocked 返回命令执行器（惰性创建，调用方需持锁）。
func (s *Service) runnerLocked() *Runner {
	if s.runner == nil {
		s.runner = NewRunner()
	}
	return s.runner
}

// exec 返回命令执行器（供只读采集使用；写操作持锁后直接用 runnerLocked）。
func (s *Service) exec() *Runner {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.runnerLocked()
}

// available 当前环境是否有可用的 ip 命令。
func (s *Service) available() bool {
	return s.exec().Exists(`ip`)
}

// familyFlag 地址族对应的 ip 参数。
func familyFlag(family string) string {
	if strings.Compare(normalizeFamily(family), `ipv6`) == 0 {
		return `-6`
	}
	return `-4`
}

// normalizeFamily 归一化地址族取值（默认 ipv4）。
func normalizeFamily(family string) string {
	if strings.EqualFold(strings.TrimSpace(family), `ipv6`) {
		return `ipv6`
	}
	return `ipv4`
}

// Status 路由管理环境状态（含读写权限与网卡清单）。
func (s *Service) Status() *routedata.Status {
	st := &routedata.Status{Supported: true, Permission: s.Permission()}
	if !s.available() {
		// 没有 ip 命令时权限无从探测（探测本身就要执行 ip），
		// 但仍回一个明确结论：前端据此渲染「为何不能改」而不是一片空白。
		st.Supported = false
		st.Permission = unavailablePermission()
		st.Message = `未检测到 ip 命令（iproute2），无法管理路由`
		return st
	}
	st.Available = true
	st.Devices = s.Devices()
	st.IPForward = s.ipForwardEnabled()
	st.RPFilter = s.rpFilterMode()
	if st.Permission.CanWrite {
		st.Message = `路由管理已就绪`
	} else {
		st.Message = st.Permission.Reason
	}
	return st
}
