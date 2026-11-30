// registry_check.go 镜像仓库连通性检测。
//
// 认证仓库走 Docker daemon 的 /auth 接口（client.RegistryLogin）：由 daemon
// 完成 challenge / token 全流程并校验凭据，纯校验、不落 ~/.docker/config.json。
// 匿名仓库直接探测 {protocol}://{url}/v2/ 可达性（2xx 与 401 均视为可达）。
// 检测结果写回条目的 status / message，供列表展示最近一次检测结论。
package container

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	registrydata "cnb.cool/liumou178/GoPanel/internal/model/registry"
	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
	registryrepo "cnb.cool/liumou178/GoPanel/internal/repository/registry"
	"cnb.cool/liumou178/GoPanel/internal/secret"

	"github.com/moby/moby/client"
)

// registryPingTimeout 匿名仓库 HTTP 探测超时。
const registryPingTimeout = 10 * time.Second

// CheckRegistry 检测仓库连通性并写回最近检测结果。
func (s *Service) CheckRegistry(id uint) (*RegistryItem, error) {
	repo := registryrepo.New()
	m, err := repo.GetBy(&registrydata.QueryRequest{Id: id})
	if err != nil {
		return nil, err
	}
	var message string
	if m.Auth {
		password, derr := secret.Decrypt(m.Password, secret.ContextRegistryCredential)
		switch {
		case strings.TrimSpace(m.Username) == ``:
			message = `仓库用户名缺失，请重新编辑保存`
		case derr != nil || password == ``:
			message = `仓库密码缺失或解密失败，请重新编辑保存`
		default:
			message = s.registryLogin(m, password)
		}
	} else {
		message = registryPing(m)
	}
	status := registrydata.StatusSuccess
	if message != `` {
		status = registrydata.StatusFail
	}
	if err := repo.UpdateStatus(id, status, message); err != nil {
		return nil, err
	}
	m.Status, m.Message = status, message
	return newRegistryItem(m), nil
}

// CheckAllRegistries 检测全部镜像仓库凭据；返回成功 / 失败数量。
//
// 定时检测入口；单个仓库失败只影响自身状态。
func (s *Service) CheckAllRegistries() (int, int) {
	rows, err := registryrepo.New().List(nil)
	if err != nil {
		return 0, 0
	}
	ok, fail := 0, 0
	for _, m := range rows {
		item, err := s.CheckRegistry(m.Id)
		if err != nil || item == nil || item.Status != registrydata.StatusSuccess {
			fail++
			continue
		}
		ok++
	}
	return ok, fail
}

// registryLogin 通过 daemon /auth 校验凭据；返回空串表示成功，否则为失败原因。
//
// 注意：/auth 只校验，不会持久化到 daemon 的 config.json；真正拉取时
// 仍需由 registry_auth.go 生成 X-Registry-Auth 头，两者缺一不可。
func (s *Service) registryLogin(m *registrydata.Registry, password string) string {
	cli, err := s.Client()
	if err != nil {
		return `连接 Docker 引擎失败: ` + err.Error()
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	if _, err := cli.RegistryLogin(ctx, client.RegistryLoginOptions{
		Username:      m.Username,
		Password:      password,
		ServerAddress: m.URL,
	}); err != nil {
		return fmt.Sprintf(`登录校验失败（%s）: %v`, m.URL, err)
	}
	return ``
}

// registryPing 探测匿名仓库 /v2/ 端点；返回空串表示可达，否则为失败原因。
func registryPing(m *registrydata.Registry) string {
	// 经 httpx 走面板「代理地址」设置（registry 可能为境外仓库）
	httpClient := httpx.Client(registryPingTimeout)
	resp, err := httpClient.Get(m.Protocol + `://` + m.URL + `/v2/`)
	if err != nil || resp == nil {
		return fmt.Sprintf(`探测失败（%s）: %v`, m.URL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// 2xx = 匿名可访问；401 = 端点可达但要求认证（匿名拉取可能受限）
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode/100 == 2 {
		return ``
	}
	return fmt.Sprintf(`探测返回异常状态码 %d（%s）`, resp.StatusCode, m.URL)
}
