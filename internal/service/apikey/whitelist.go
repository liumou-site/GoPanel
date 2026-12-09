// whitelist.go API Key 的白名单校验、规范化与请求验证能力。
// 自 apikey.go 拆出以满足单文件行数规范（验证域：Verify + 白名单工具）。
package apikey

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
)

// Identity 一次 API Key 鉴权命中的结果：归属用户与 Key 标识。
type Identity struct {
	User  string
	KeyID string
}

// Verify 校验请求携带的 Key：总开关开启、Key 存在且启用、来源 IP 命中白名单。
// 通过时返回 Key 所属用户 ID（兼容旧调用方）。
func Verify(key, clientIP string) (string, bool) {
	identity, ok := VerifyIdentity(key, clientIP)
	return identity.User, ok
}

// VerifyIdentity 与 Verify 同口径，同时返回 Key 标识，供后续按 Key 权限判定。
func VerifyIdentity(key, clientIP string) (Identity, bool) {
	if strings.Compare(key, ``) == 0 {
		return Identity{}, false
	}
	st := snapshot()
	if !st.Enabled {
		return Identity{}, false
	}
	for _, k := range st.Keys {
		// 常数时间比较：API Key 是长期有效的登录凭据（等价于密码），逐字节
		// 提前返回的 == 会把「前多少位猜对」通过响应耗时泄漏出去。
		matched := subtle.ConstantTimeCompare([]byte(k.Key), []byte(key)) == 1
		if !matched || !k.Enabled {
			continue
		}
		if !ipAllowed(k.Whitelist, clientIP) {
			return Identity{}, false
		}
		return Identity{User: k.CreatedBy, KeyID: k.ID}, true
	}
	return Identity{}, false
}

// FailReason 说明一次失败的 Verify 具体卡在哪一步（供日志与排障使用）。
//
// 三个失败点处置完全不同：功能没开启要去设置里打开、密钥不存在或已禁用要去
// 密钥列表核对、来源 IP 不在白名单要去改该密钥的来源限制。调用方对外只能给
// 一句统一文案，所以把判定过程复述到日志里。**不回显密钥内容**。
func FailReason(key, clientIP string) string {
	if strings.Compare(key, ``) == 0 {
		return `API Key 鉴权失败：请求未携带 ` + HeaderName + ` 请求头`
	}
	st := snapshot()
	if !st.Enabled {
		return `API Key 鉴权失败：API Key 功能未启用`
	}
	for _, k := range st.Keys {
		// 与 Verify 同口径：常数时间比较，避免通过耗时差异逐位试探密钥
		if subtle.ConstantTimeCompare([]byte(k.Key), []byte(key)) != 1 {
			continue
		}
		if !k.Enabled {
			return `API Key 鉴权失败：命中的密钥已被禁用`
		}
		if !ipAllowed(k.Whitelist, clientIP) {
			return fmt.Sprintf(`API Key 鉴权失败：来源 IP %s 不在该密钥的 IP 白名单内`, clientIP)
		}
		return `API Key 鉴权失败：密钥通过校验但未解析出用户`
	}
	return `API Key 鉴权失败：请求携带的密钥不存在`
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
		if strings.Compare(item, ``) == 0 {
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
		if strings.Compare(item, ``) == 0 || seen[item] {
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
