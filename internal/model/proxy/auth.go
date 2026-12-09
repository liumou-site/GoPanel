// auth.go 站点授权访问（HTTP Basic Auth）的用户列表编解码。
//
// auth_users 落库形态为 JSON 数组，password 字段持有面板主密钥加密后的密文
// （上下文 secret.ContextProxyAuthUser），任何接口都不回传密码明文；
// 渲染时（nginx htpasswd / caddy basic_auth）按需解密并哈希。
package proxy

import (
	"encoding/json"
	"strings"
)

// SiteAuthUser 授权访问用户。
type SiteAuthUser struct {
	Username string `json:"username"` // 用户名
	// 密码（落库前已加密；内存中临时持有明文用于哈希）
	// #nosec G117 -- 命中 secret 关键字属误报：序列化前调用方已加密（见 EncodeAuthUsers）
	Password string `json:"password"`
}

// ParseAuthUsers 解析 auth_users JSON（容错：空串/损坏数据返回空列表）
func (m *ReverseProxy) ParseAuthUsers() []SiteAuthUser {
	raw := strings.TrimSpace(m.AuthUsers)
	if strings.Compare(raw, ``) == 0 {
		return nil
	}
	users := []SiteAuthUser{}
	if err := json.Unmarshal([]byte(raw), &users); err != nil {
		return nil
	}
	return users
}

// EncodeAuthUsers 序列化授权用户列表（调用方负责先加密密码）
func EncodeAuthUsers(users []SiteAuthUser) (string, error) {
	if len(users) == 0 {
		return ``, nil
	}
	// #nosec G117 -- users 内的密码由调用方先加密（见函数注释），此处不落明文
	data, err := json.Marshal(users)
	if err != nil {
		return ``, err
	}
	return string(data), nil
}

// AuthEnabledOn 是否启用授权访问
func (m *ReverseProxy) AuthEnabledOn() bool {
	return strings.Compare(m.AuthEnabled, `on`) == 0
}
