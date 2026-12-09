// auth.go 站点授权访问（HTTP Basic Auth）：密码加密落库、编辑合并与授权文件同步。
//
// 密码以面板主密钥加密（secret.ContextProxyAuthUser）落库，任何接口不回传明文；
// 编辑时密码留空表示沿用原密码（服务端按用户名合并旧密文）。
// nginx 系站点保存/关闭授权时同步落盘或清理生效配置目录下的 htpasswd 文件；
// caddy 的 basic_auth 为渲染期内联 bcrypt，无需落盘。
package proxy

import (
	"fmt"
	"strings"

	proxydata "cnb.cool/liumou178/GoPanel/internal/model/proxy"

	berrors "cnb.cool/liumou178/GoPanel/internal/errors"
	"cnb.cool/liumou178/GoPanel/internal/secret"
	configsyncsvc "cnb.cool/liumou178/GoPanel/internal/service/sysconfig/configsync"
)

// PrepareAuthUsers 规范化授权用户并加密密码（Create/Update 落库前调用）。
// prev 为编辑前的库中记录（Create 传 nil）：密码留空的行按用户名沿用旧密文。
func (s *Service) PrepareAuthUsers(m *proxydata.ReverseProxy, prev *proxydata.ReverseProxy) error {
	if !m.AuthEnabledOn() {
		m.AuthUsers = ``
		m.AuthUserNames = nil
		return nil
	}
	users := m.ParseAuthUsers()
	if len(users) == 0 {
		return fmt.Errorf(`%w: 已启用授权访问但未填写用户`, berrors.ErrInvalidInput)
	}
	var old []proxydata.SiteAuthUser
	if prev != nil {
		old = prev.ParseAuthUsers()
	}
	final := make([]proxydata.SiteAuthUser, 0, len(users))
	seen := make(map[string]struct{}, len(users))
	for _, u := range users {
		username := strings.TrimSpace(u.Username)
		if strings.Compare(username, ``) == 0 {
			continue
		}
		if _, dup := seen[username]; dup {
			continue // 重名用户去重，后者保留
		}
		seen[username] = struct{}{}
		password := strings.TrimSpace(u.Password)
		switch {
		case strings.Compare(password, ``) != 0:
			enc, err := secret.Encrypt(password, secret.ContextProxyAuthUser)
			if err != nil {
				return fmt.Errorf(`加密授权用户 %s 的密码失败: %w`, username, err)
			}
			final = append(final, proxydata.SiteAuthUser{Username: username, Password: enc})
		default:
			// 密码留空：沿用库中同名用户密文；旧记录没有则拒绝（避免静默生成无法登录的用户）
			kept := false
			for _, o := range old {
				if strings.Compare(o.Username, username) == 0 && strings.Compare(o.Password, ``) != 0 {
					final = append(final, proxydata.SiteAuthUser{Username: username, Password: o.Password})
					kept = true
					break
				}
			}
			if !kept {
				return fmt.Errorf(`%w: 用户 %s 未填写密码`, berrors.ErrInvalidInput, username)
			}
		}
	}
	if len(final) == 0 {
		return fmt.Errorf(`%w: 已启用授权访问但未填写用户`, berrors.ErrInvalidInput)
	}
	encoded, err := proxydata.EncodeAuthUsers(final)
	if err != nil {
		return err
	}
	m.AuthUsers = encoded
	return nil
}

// SyncSiteAuthFile 按授权状态同步 htpasswd 文件（nginx 系生效配置目录）。
// 失败仅返回错误供调用方记录，不影响站点数据本身。
func (s *Service) SyncSiteAuthFile(m *proxydata.ReverseProxy) error {
	svc := configsyncsvc.ConfigSyncSvc
	if !m.AuthEnabledOn() {
		svc.RemoveSiteAuthFile(m)
		return nil
	}
	_, err := svc.ExportSiteAuthFile(m)
	return err
}

// authUserNames 从库中记录解析授权用户名列表（回显用，不含密码）
func authUserNames(m *proxydata.ReverseProxy) []string {
	users := m.ParseAuthUsers()
	names := make([]string, 0, len(users))
	for _, u := range users {
		if name := strings.TrimSpace(u.Username); strings.Compare(name, ``) != 0 {
			names = append(names, name)
		}
	}
	return names
}
