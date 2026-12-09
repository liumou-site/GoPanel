// entries.go 白名单条目的业务操作（校验、去重、读改写持久化）。
// handler 只做参数绑定与错误映射，读写编排与领域规则收敛在本包。
package ipwhitelist

import (
	"errors"
	"net"
	"strings"
	"time"
)

// 领域错误（handler 据此映射 HTTP 状态码）。
var (
	// ErrInvalidIP IP 或 CIDR 段格式不合法
	ErrInvalidIP = errors.New(`无效的 IP 地址或 CIDR 段`)
	// ErrDuplicateIP 条目已存在于白名单
	ErrDuplicateIP = errors.New(`该 IP 已在白名单中`)
	// ErrEntryNotFound 条目不在白名单
	ErrEntryNotFound = errors.New(`该 IP 不在白名单中`)
)

// Add 校验并新增单个 IP/CIDR 条目（重复加入报错）。
func Add(ip, remark string) error {
	ip = strings.TrimSpace(ip)
	if strings.Compare(ip, ``) == 0 {
		return ErrInvalidIP
	}
	if !validIP(ip) {
		return ErrInvalidIP
	}
	entries, err := LoadEntries()
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.Compare(e.IP, ip) == 0 {
			return ErrDuplicateIP
		}
	}
	entries = append(entries, Entry{IP: ip, Remark: strings.TrimSpace(remark), Created: time.Now().Unix()})
	return SaveEntries(entries)
}

// Remove 从白名单移除条目（不存在报错）。
func Remove(ip string) error {
	ip = strings.TrimSpace(ip)
	entries, err := LoadEntries()
	if err != nil {
		return err
	}
	kept := make([]Entry, 0, len(entries))
	for _, e := range entries {
		if strings.Compare(e.IP, ip) != 0 {
			kept = append(kept, e)
		}
	}
	if len(kept) == len(entries) {
		return ErrEntryNotFound
	}
	return SaveEntries(kept)
}

// validIP 校验单个 IP 或 CIDR 段格式。
func validIP(s string) bool {
	if strings.Contains(s, `/`) {
		_, _, err := net.ParseCIDR(s)
		return err == nil
	}
	return net.ParseIP(strings.TrimSpace(s)) != nil
}
