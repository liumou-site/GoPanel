// registry_auth.go 镜像仓库凭据解析与 Docker Engine 认证注入。
//
// 背景：Docker daemon 的 /auth 只做一次凭据校验，不会把凭据持久化到
// daemon 的配置里；真正执行 docker pull / 更新检测时，必须通过
// X-Registry-Auth 头把 AuthConfig 传给对应请求。此前面板只做了 /auth
// 检测，拉取路径仍匿名请求，私有仓库（例如 CNB 制品库）会直接返回
// unauthorized。
//
// 这里按镜像引用中的 host 匹配面板已保存的仓库凭据，统一生成
// Docker 需要的 base64url AuthConfig；拉取 / 摘要检测共用同一份逻辑。
package container

import (
	"context"
	"fmt"
	"net"
	"strings"

	logger "cnb.cool/liumou178/GoPanel/internal/log"
	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	registryrepo "cnb.cool/liumou178/GoPanel/internal/repository/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	authconfig "github.com/moby/moby/api/pkg/authconfig"
	registrytypes "github.com/moby/moby/api/types/registry"
	"github.com/moby/moby/client"
	"go.uber.org/zap"
)

// registryAuthInfo 一次认证所需的完整信息。
//
// encoded 是 X-Registry-Auth 的值；password 只在进程内用于调用
// daemon /auth 做一次登录校验，绝不写日志、不返回接口。
type registryAuthInfo struct {
	encoded    string // base64url AuthConfig
	server     string // 匹配到的仓库地址（host[:port]）
	username   string // 登录用户名
	password   string // 解密后的密码（仅内存）
	registryID uint   // 仓库主键，便于排障关联
}

// registryAuthForImage 查询与镜像 host 匹配的仓库凭据。
//
// 未匹配、匿名仓库、密码未配置时返回 (nil, nil)；匹配到认证仓库但
// 密码无法解密 / 用户名为空时返回错误，让拉取在发起前就给出可操作提示，
// 而不是把问题留给引擎的 unauthorized。
func (s *Service) registryAuthForImage(image string) (*registryAuthInfo, error) {
	rows, err := registryrepo.New().List(nil)
	if err != nil {
		// 数据库尚未就绪时不影响公共镜像拉取；私有镜像会由引擎报未授权，
		// 把真正的数据库错误留给检测 / 设置页面展示。
		return nil, nil
	}
	return registryAuthFromRows(image, rows)
}

// registryAuthFromRows 纯函数版本，便于单测覆盖 host 匹配与解密分支。
func registryAuthFromRows(image string, rows []*registrydata.Registry) (*registryAuthInfo, error) {
	host, ok := registryHostForImage(image)
	if !ok {
		return nil, nil
	}
	for _, m := range rows {
		if m == nil || !m.Auth {
			continue
		}
		if !registryHostMatches(m.URL, host) {
			continue
		}
		if strings.TrimSpace(m.Username) == `` {
			return nil, fmt.Errorf(`镜像仓库 %s 启用认证但用户名为空，请重新编辑保存`, m.URL)
		}
		password, derr := secret.Decrypt(m.Password, secret.ContextRegistryCredential)
		if derr != nil || password == `` {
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
func registryHostForImage(image string) (string, bool) {
	ref, ok := parseImageRef(strings.TrimSpace(image))
	if !ok {
		return ``, false
	}
	if ref.host == `` {
		return dockerHubHost, true
	}
	return canonicalRegistryHost(ref.host), true
}

// canonicalRegistryHost 归一化 host[:port]：去协议、路径、尾斜杠，转小写；
// 443/80 默认端口省略，避免 `docker.cnb.cool:443` 与 `docker.cnb.cool`
// 被当成两个仓库。
func canonicalRegistryHost(raw string) string {
	host := strings.ToLower(strings.TrimSpace(raw))
	if idx := strings.Index(host, `://`); idx >= 0 {
		host = host[idx+3:]
	}
	if cut := strings.IndexAny(host, `/?`); cut >= 0 {
		host = host[:cut]
	}
	host = strings.TrimRight(host, `/`)
	if h, port, err := net.SplitHostPort(host); err == nil {
		switch port {
		case `443`, `80`:
			if strings.Contains(h, `:`) {
				h = `[` + h + `]`
			}
			host = h
		}
	}
	return host
}

// registryHostMatches 仓库表地址与镜像 host 是否一致；Docker Hub 的多个
// 官方域名视为同一仓库。
func registryHostMatches(registryURL, imageHost string) bool {
	a := canonicalRegistryHost(registryURL)
	b := canonicalRegistryHost(imageHost)
	if a == b {
		return true
	}
	if isDockerHubHost(a) && isDockerHubHost(b) {
		return true
	}
	return false
}

// shouldSendAuthToRef 判断某条待拉取引用是否应带这份凭据。镜像站改写后的
// host 与凭据仓库不同（比如 Docker Hub 凭据 + 加速站）时不带，避免把
// Docker Hub 凭据误发给第三方镜像站。
func shouldSendAuthToRef(info *registryAuthInfo, ref string) bool {
	if info == nil {
		return false
	}
	host, ok := registryHostForImage(ref)
	if !ok {
		return false
	}
	return registryHostMatches(info.server, host)
}

// loginRegistryAuth 通过 daemon /auth 做一次登录校验；Docker daemon 不持久化
// 这里的结果，真正的拉取认证仍由 X-Registry-Auth 头携带。
func loginRegistryAuth(ctx context.Context, cli *client.Client, info *registryAuthInfo) error {
	if info == nil {
		return nil
	}
	if _, err := cli.RegistryLogin(ctx, client.RegistryLoginOptions{
		Username:      info.username,
		Password:      info.password,
		ServerAddress: info.server,
	}); err != nil {
		return fmt.Errorf(`镜像仓库 %s 登录失败：%w`, info.server, err)
	}
	return nil
}

// recordRegistryPullAuthResult 把“实际拉取阶段”的认证结论回写到仓库条目。
//
// 成功说明网络可达且认证通过；失败时只处理明确的认证失败
// （登录失败 / unauthorized / denied / 401 / 403）；网络超时、镜像不存在
// 等错误不修改状态。
func (s *Service) recordRegistryPullAuthResult(info *registryAuthInfo, err error) {
	if info == nil || info.registryID == 0 {
		return
	}
	if err == nil {
		if uerr := registryrepo.New().UpdateCheckStatus(&registrydata.UpdateCheckStatusParams{
			Id:             info.registryID,
			NetworkStatus:  registrydata.StatusSuccess,
			NetworkMessage: `最近一次拉取成功，仓库可访问`,
			AuthStatus:     registrydata.StatusSuccess,
			AuthMessage:    `最近一次拉取认证通过`,
		}); uerr != nil {
			logger.Warn(`回写镜像仓库拉取认证状态失败`,
				zap.String(`registry`, info.server), zap.Error(uerr))
		}
		return
	}
	lower := strings.ToLower(err.Error())
	authFailed := strings.Contains(lower, `unauthorized`) ||
		strings.Contains(lower, `denied`) ||
		strings.Contains(lower, `authentication`) ||
		strings.Contains(lower, `401`) ||
		strings.Contains(lower, `403`) ||
		strings.Contains(lower, `登录失败`)
	if !authFailed {
		return
	}
	message := fmt.Sprintf(`拉取镜像认证失败: %v`, err)
	if len(message) > 500 {
		message = message[:500]
	}
	if uerr := registryrepo.New().UpdateCheckStatus(&registrydata.UpdateCheckStatusParams{
		Id:             info.registryID,
		NetworkStatus:  registrydata.StatusSuccess,
		NetworkMessage: `最近一次拉取请求已到达仓库`,
		AuthStatus:     registrydata.StatusFail,
		AuthMessage:    message,
	}); uerr != nil {
		logger.Warn(`回写镜像仓库拉取认证状态失败`,
			zap.String(`registry`, info.server), zap.Error(uerr))
	}
}

// registryAuthForRef 返回该引用应携带的认证头；引用 host 与凭据仓库不一致
// （例如经第三方镜像站改写 Docker Hub 引用）时返回空，避免凭据外发。
func registryAuthForRef(info *registryAuthInfo, ref string) string {
	if info == nil || !shouldSendAuthToRef(info, ref) {
		return ``
	}
	return info.encoded
}
