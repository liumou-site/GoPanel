// Request.go 堡垒机域的写操作请求体（入参）。
package bastion

import "strings"

// FormCheckRequest 表单连通性检测请求（保存前实测，不落库、不回写状态）。
//
// 新增模式（Uuid 为空）直接使用表单凭据拨号；
// 编辑模式（Uuid 非空）且凭据字段留空时，回退使用已托管凭据检测（需通过安全码门禁），
// 地址/端口/用户名/认证方式仍以表单填写为准，便于改完立即验证。
type FormCheckRequest struct {
	Uuid       string `json:"uuid"`        // 主机UUID
	Name       string `json:"name"`        // 名称
	Host       string `json:"host"`        // 主机记录
	Port       int    `json:"port"`        // 端口或端口范围
	Username   string `json:"username"`    // 用户名
	AuthType   string `json:"auth_type"`   // 认证方式（password/key）
	Password   string `json:"password"`    // 是否允许密码认证
	PrivateKey string `json:"private_key"` // 私钥内容
	Passphrase string `json:"passphrase"`  // 私钥口令
	// LocalKeyName 本机私钥文件名（如 id_ed25519），非空时从面板所在机器
	// 目标用户的 ~/.ssh 目录读取私钥，与 PrivateKey 二选一
	LocalKeyName string `json:"local_key_name"`
	// LocalKeyUser 读取本机私钥的目标用户（默认取当前登录用户名，否则 root）
	LocalKeyUser string `json:"local_key_user"`
}

// HasCredential 表单中是否填写了凭据
func (r *FormCheckRequest) HasCredential() bool {
	return strings.Compare(strings.TrimSpace(r.Password), ``) != 0 || strings.Compare(strings.TrimSpace(r.PrivateKey), ``) != 0
}

// ConnectRequest 发起连接请求。
//
// 主机已托管凭据时无需携带本结构中的任何字段，面板使用已保存的密文凭据；
// 主机配置为「不记住凭据」（或缺少托管凭据）时，必须在本次请求中临时输入
// 密码或私钥，凭据仅用于签发一次性连接票据，不落库、不回写。
type ConnectRequest struct {
	Username   string `json:"username"`    // 登录用户名；留空沿用主机配置的用户名
	Password   string `json:"password"`    // 密码认证时临时输入的密码
	PrivateKey string `json:"private_key"` // 私钥认证时临时粘贴的 PEM 内容
	Passphrase string `json:"passphrase"`  // 私钥口令（可选）
}

// HasCredential 本次请求是否携带了凭据
func (r *ConnectRequest) HasCredential() bool {
	return strings.Compare(strings.TrimSpace(r.Password), ``) != 0 || strings.Compare(strings.TrimSpace(r.PrivateKey), ``) != 0
}
