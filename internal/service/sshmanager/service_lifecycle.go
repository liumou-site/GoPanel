package sshmanager

// service_lifecycle.go SSH 服务的重启/重载与通用小工具。
// 从 service.go 抽离以控制单文件行数。

import (
	"fmt"
	"strings"
)

// Restart 重启/重载 SSH 服务
// （重载失败时回退为 restart：sshd 的部分指令不支持热重载）
func (s *Service) Restart(action string) error {
	if !s.hasSystemd() {
		return ErrNotAvailable
	}
	unit := s.serviceName()
	var lastErr error
	var actions []string
	switch action {
	case `reload`:
		actions = []string{`reload`, `restart`}
	case `restart`, ``:
		actions = []string{`restart`}
	default:
		return fmt.Errorf(`%w: 不支持的操作 %s`, ErrInvalidInput, action)
	}
	for _, act := range actions {
		if out, err := s.run(`systemctl`, act, unit); err != nil {
			lastErr = fmt.Errorf(`systemctl %s %s 失败: %s`, act, unit, firstNonEmpty(out, err.Error()))
			continue
		}
		return nil
	}
	return lastErr
}

// firstNonEmpty 返回首个非空字符串
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.Compare(strings.TrimSpace(v), ``) != 0 {
			return strings.TrimSpace(v)
		}
	}
	return ``
}
