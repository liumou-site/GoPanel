// auth_render.go 站点授权访问（HTTP Basic Auth）的配置渲染与授权文件落盘。
//
// nginx 系：引用 <配置目录>/gopanel_auth_<站点>.htpasswd（{SHA} 格式，
// nginx / openresty 通用），指令注入 server 块；caddy：basic_auth 指令
// 内联 bcrypt 哈希（Caddy 不支持 {SHA}，必须 bcrypt）。
// 四层代理（stream / layer4）不适用 Basic Auth，渲染方不调用。
package configsync

import (
	"crypto/sha1" // #nosec G505 -- nginx htpasswd 的 {SHA} 格式就是 SHA-1，格式约束而非安全选择
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	"cnb.cool/liumou178/GoPanel/internal/secret"

	"golang.org/x/crypto/bcrypt"
)

// authPlain 解密后的授权用户（渲染哈希用，不落日志）
type authPlain struct {
	Username string // 解密后的授权用户名（敏感，不得写入日志）
	Password string // 解密后的授权密码明文（敏感，不得写入日志）
}

// siteAuthUsers 解密站点的授权用户列表（用户名/密码为空、解密失败的条目跳过）
func siteAuthUsers(proxy *proxydata.ReverseProxy) []authPlain {
	users := proxy.ParseAuthUsers()
	out := make([]authPlain, 0, len(users))
	for _, u := range users {
		username := strings.TrimSpace(u.Username)
		if strings.Compare(username, ``) == 0 || strings.Compare(u.Password, ``) == 0 {
			continue
		}
		plain, err := secret.Decrypt(u.Password, secret.ContextProxyAuthUser)
		if err != nil {
			continue // 单个用户解密失败不阻断渲染
		}
		out = append(out, authPlain{Username: username, Password: plain})
	}
	return out
}

// AuthFileName 站点授权文件名（nginx 系 htpasswd）
func AuthFileName(siteName string) string {
	return `gopanel_auth_` + safeFileName(siteName) + `.htpasswd`
}

// authFilePath 授权文件路径（kind 生效配置目录内；目录不可得时返回空）
func authFilePath(kind, siteName string) string {
	dir, err := configDirFor(kind)
	if err != nil || strings.Compare(dir, ``) == 0 {
		return ``
	}
	return filepath.Join(dir, AuthFileName(siteName))
}

// renderNginxAuthLines nginx 系站点的授权访问指令（未启用/无有效用户返回空）
func (s *ConfigSyncService) renderNginxAuthLines(kind string, proxy *proxydata.ReverseProxy, indent string) string {
	if !proxy.AuthEnabledOn() {
		return ``
	}
	if len(siteAuthUsers(proxy)) == 0 {
		return ``
	}
	path := authFilePath(kind, proxy.Name)
	if strings.Compare(path, ``) == 0 {
		return ``
	}
	realm := strings.TrimSpace(proxy.AuthRealm)
	if strings.Compare(realm, ``) == 0 {
		realm = `Authorized`
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%sauth_basic %q;\n", indent, realm)
	sb.WriteString(indent + `auth_basic_user_file ` + path + ";\n")
	return sb.String()
}

// renderCaddyAuthLines caddy 站点的 basic_auth 指令（内联 bcrypt，未启用/无有效用户返回空）
func (s *ConfigSyncService) renderCaddyAuthLines(proxy *proxydata.ReverseProxy, indent string) string {
	if !proxy.AuthEnabledOn() {
		return ``
	}
	users := siteAuthUsers(proxy)
	if len(users) == 0 {
		return ``
	}
	var sb strings.Builder
	sb.WriteString(indent + "basic_auth {\n")
	for _, u := range users {
		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.DefaultCost)
		if err != nil {
			continue
		}
		fmt.Fprintf(&sb, "%s\t%s %s\n", indent, quoteCaddyToken(u.Username), string(hash))
	}
	sb.WriteString(indent + "}\n")
	return sb.String()
}

// htpasswdLines nginx 系 htpasswd 文件内容（{SHA} 格式）。
//
// #nosec G401 -- 这里的 SHA-1 不是「我们选了弱哈希」，而是 nginx / openresty
// 的 htpasswd 只认 {SHA}（= SHA-1）这种口令摘要格式。换 SHA-256 会导致
// nginx 无法校验（口令全部失效），安全性由传输层与站点访问控制承担。
func htpasswdLines(proxy *proxydata.ReverseProxy) []string {
	users := siteAuthUsers(proxy)
	lines := make([]string, 0, len(users))
	for _, u := range users {
		sum := sha1.Sum([]byte(u.Password))
		lines = append(lines, fmt.Sprintf("%s:{SHA}%s", u.Username, base64.StdEncoding.EncodeToString(sum[:])))
	}
	return lines
}

// ExportSiteAuthFile 把站点授权用户写入全部 nginx 系生效配置目录的 htpasswd 文件
// （nginx 与 openresty 配置目录可能不同，全部落盘保证任一服务引用可用）。
// 四层代理不适用 Basic Auth。返回实际写入的文件路径列表；
// 未启用授权或无有效用户时返回空列表。
func (s *ConfigSyncService) ExportSiteAuthFile(proxy *proxydata.ReverseProxy) ([]string, error) {
	if !proxy.AuthEnabledOn() || strings.EqualFold(proxy.Type, proxydata.SiteTypeTCP) {
		return nil, nil
	}
	lines := htpasswdLines(proxy)
	if len(lines) == 0 {
		return nil, nil
	}
	written := []string{}
	for _, kind := range []string{`nginx`, `openresty`} {
		path := authFilePath(kind, proxy.Name)
		if strings.Compare(path, ``) == 0 {
			continue
		}
		cleaned, err := safeConfigPath(kind, path)
		if err != nil {
			return written, fmt.Errorf(`授权文件路径不合法: %w`, err)
		}
		if err := atomicWriteFile(cleaned, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
			return written, err
		}
		written = append(written, cleaned)
	}
	return written, nil
}

// RemoveSiteAuthFile 站点关闭授权/删除时清理 nginx 系配置目录下的授权文件（尽力而为）
func (s *ConfigSyncService) RemoveSiteAuthFile(proxy *proxydata.ReverseProxy) {
	for _, kind := range []string{`nginx`, `openresty`} {
		path := authFilePath(kind, proxy.Name)
		if strings.Compare(path, ``) == 0 {
			continue
		}
		if cleaned, err := safeConfigPath(kind, path); err == nil {
			_ = os.Remove(cleaned)
		}
	}
}
