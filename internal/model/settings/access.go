// access.go 访问地址设置（系统设置「访问地址」组）的领域结构体。
//
// 配置持久化于框架 KV（`system.access`），供客户端拼接已安装应用端口的
// 访问 URL：`访问地址 → scheme://主机` 与容器映射端口组合（如
// `http://192.168.1.10:12395` + 端口 `8080` → `http://192.168.1.10:8080`）。
package settings

// AccessSettings 访问地址配置（保存于 KV `system.access`）。
type AccessSettings struct {
	// Address 访问地址：协议可缺省（自动补 http://），如 http://1.2.3.4:12395、
	// https://panel.example.com；留空表示未配置（客户端回退当前页面主机）
	Address string `json:"address"`
	// UpdatedAt 最近一次修改时间（Unix 秒，0=从未保存）
	UpdatedAt int64 `json:"updated_at"`
}

// SaveAccessRequest 保存访问地址的请求体（POST /manager/settings/access）。
type SaveAccessRequest struct {
	// Address 访问地址（留空表示清除）
	Address string `json:"address"`
}
