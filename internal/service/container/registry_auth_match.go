// registry_auth_match.go 仓库凭据的端点过滤与 host 匹配（纯函数，便于单测）。
package container

import (
	"fmt"
	"strings"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	authconfig "github.com/moby/moby/api/pkg/authconfig"
	registrytypes "github.com/moby/moby/api/types/registry"
)

type registryAuthRowsParams struct {
	image           string
	endpoint        string
	defaultEndpoint string
	rows            []*registrydata.Registry
	bindings        map[uint][]string
}

// registryAuthFromRowsAt 按端点过滤后的凭据匹配（纯函数，便于单测）。
func registryAuthFromRowsAt(in registryAuthRowsParams) (*registryAuthInfo, error) {
	return registryAuthFromRowsFiltered(in.image, in.rows, func(m *registrydata.Registry) bool {
		return registryEngineBound(in.bindings[m.Id], in.endpoint, in.defaultEndpoint)
	})
}

// registryEngineBound 判断仓库绑定是否覆盖目标端点：空绑定仅命中默认引擎。
func registryEngineBound(bound []string, endpoint, defaultEndpoint string) bool {
	if strings.Compare(strings.TrimSpace(endpoint), ``) == 0 {
		return false
	}
	if len(bound) == 0 {
		return strings.Compare(defaultEndpoint, ``) != 0 && strings.Compare(endpoint, defaultEndpoint) == 0
	}
	for _, item := range bound {
		if strings.Compare(item, endpoint) == 0 {
			return true
		}
	}
	return false
}

// registryAuthFromRowsFiltered 带绑定过滤的 host 匹配与凭据构造。
func registryAuthFromRowsFiltered(image string, rows []*registrydata.Registry,
	bound func(*registrydata.Registry) bool,
) (*registryAuthInfo, error) {
	host, ok := registryHostForImage(image)
	if !ok {
		return nil, nil
	}
	for _, m := range rows {
		if m == nil || !m.Auth {
			continue
		}
		if bound != nil && !bound(m) {
			continue
		}
		if !registryHostMatches(m.URL, host) {
			continue
		}
		if strings.Compare(strings.TrimSpace(m.Username), ``) == 0 {
			return nil, fmt.Errorf(`镜像仓库 %s 启用认证但用户名为空，请重新编辑保存`, m.URL)
		}
		password, derr := secret.Decrypt(m.Password, secret.ContextRegistryCredential)
		if derr != nil || strings.Compare(password, ``) == 0 {
			return nil, fmt.Errorf(`镜像仓库 %s 的密码缺失或解密失败，请重新编辑保存`, m.URL)
		}
		encoded, eerr := authconfig.Encode(registrytypes.AuthConfig{
			Username:      m.Username,
			Password:      password,
			ServerAddress: m.URL,
		})
		if eerr != nil {
			return nil, fmt.Errorf(`构造镜像仓库 %s 认证信息失败: %w`, m.URL, eerr)
		}
		return &registryAuthInfo{
			encoded:    encoded,
			server:     m.URL,
			username:   m.Username,
			password:   password,
			registryID: m.Id,
		}, nil
	}
	return nil, nil
}

// registryHostForImage 从镜像引用中取 registry host；Docker Hub 省略写法
// 统一归一到 docker.io，供仓库表匹配。
