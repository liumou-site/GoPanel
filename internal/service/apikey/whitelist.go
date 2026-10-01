// whitelist.go API Key 的白名单校验、规范化与请求验证能力。
// 自 apikey.go 拆出以满足单文件行数规范（验证域：Verify + 白名单工具）。
package apikey

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
)

// Verify 校验请求携带的 Key：总开关开启、Key 存在且启用、来源 IP 命中白名单。
// 通过时返回 Key 所属用户 ID。
func Verify(key, clientIP string) (string, bool) {
	if key == `` {
		return ``, false
	}
	st := snapshot()
	if !st.Enabled {
		return ``, false
	}
	for _, k := range st.Keys {
		if k.Key != key || !k.Enabled {
			continue
		}
		if !ipAllowed(k.Whitelist, clientIP) {
			return ``, false
		}
		return k.CreatedBy, true
	}
	return ``, false
}

// ValidateWhitelist 校验白名单：不能为空、每条必须是合法 IP/CIDR、
// 禁止表达「任意地址」（0.0.0.0/0、::/0 与未指定地址）。
func ValidateWhitelist(list []string) error {
	if len(list) == 0 {
		return fmt.Errorf(`必须设置 IP 白名单（不允许不限制来源）`)
	}
	if len(list) > maxWhitelist {
		return fmt.Errorf(`IP 白名单最多 %d 条`, maxWhitelist)
	}
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == `` {
			return fmt.Errorf(`IP 白名单存在空条目`)
		}
		if strings.Contains(item, `/`) {
			_, ipnet, err := net.ParseCIDR(item)
			if err != nil {
				return fmt.Errorf(`无效的 IP 或 CIDR 网段: %s`, item)
			}
			ones, _ := ipnet.Mask.Size()
			if ones == 0 {
				return fmt.Errorf(`不允许设置全部地址（%s 等价于不限制来源）`, item)
			}
			continue
		}
		ip := net.ParseIP(item)
		if ip == nil {
			return fmt.Errorf(`无效的 IP 或 CIDR 网段: %s`, item)
		}
		if ip.IsUnspecified() {
			return fmt.Errorf(`不允许设置全部地址（0.0.0.0 / :: 等价于不限制来源）`)
		}
	}
	return nil
}

// normalizeWhitelist 去空白、去重（保持原顺序）。
func normalizeWhitelist(list []string) []string {
	out := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == `` || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

// ipAllowed 判断客户端 IP 是否命中白名单（精确 IP 或 CIDR 包含）。
func ipAllowed(whitelist []string, clientIP string) bool {
	ip := net.ParseIP(strings.TrimSpace(clientIP))
	if ip == nil {
		return false
	}
	for _, item := range whitelist {
		item = strings.TrimSpace(item)
		if strings.Contains(item, `/`) {
			if _, ipnet, err := net.ParseCIDR(item); err == nil && ipnet.Contains(ip) {
				return true
			}
			continue
		}
		if allowed := net.ParseIP(item); allowed != nil && allowed.Equal(ip) {
			return true
		}
	}
	return false
}

// randomHex 生成 n 字节随机数的十六进制串。
func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return ``
	}
	return hex.EncodeToString(b)
}
