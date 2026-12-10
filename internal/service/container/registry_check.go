// registry_check.go 镜像仓库连接检测。
//
// 连接测试拆成两路结果，便于区分「网络不可达」与「凭据无效」：
//   - 网络访问：探测 {protocol}://{url}/v2/，2xx 与 401 均视为端点可达；
//     401 表示仓库可达但要求登录，不代表网络失败。
//   - 登录认证：认证仓库走 Docker daemon 的 /auth 接口（client.RegistryLogin），
//     由 daemon 完成 challenge / token 全流程并校验凭据，纯校验、不落
//     ~/.docker/config.json；匿名仓库标记 not_required。
//
// 检测结果分别写回 network_status / auth_status，列表可独立展示。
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
	containersettings "cnb.cool/liumou178/GoPanel/internal/service/settings/container"

	"github.com/moby/moby/client"
)

// registryPingTimeout 仓库 HTTP 探测超时。
const registryPingTimeout = 10 * time.Second

// CheckRegistry 检测仓库的网络访问与登录认证，并写回最近检测结果。
// 绑定了多个引擎时逐个校验登录，结果聚合成单状态（失败信息列出各引擎）。
func (s *Service) CheckRegistry(id uint) (*RegistryItem, error) {
	m, endpoints, bound, err := s.registryCheckTargets(id)
	if err != nil {
		return nil, err
	}
	return s.checkRegistryAtTargets(m, endpoints, bound)
}

// CheckRegistryAt 只检测指定引擎端点；端点为空时等同 CheckRegistry。
func (s *Service) CheckRegistryAt(id uint, endpoint string) (*RegistryItem, error) {
	m, endpoints, bound, err := s.registryCheckTargets(id)
	if err != nil {
		return nil, err
	}
	if strings.Compare(strings.TrimSpace(endpoint), ``) != 0 {
		endpoints = []string{endpoint}
	}
	return s.checkRegistryAtTargets(m, endpoints, bound)
}

// registryCheckTargets 取仓库、绑定关系与待检测端点：绑定为空时只测默认引擎。
func (s *Service) registryCheckTargets(id uint) (*registrydata.Registry, []string, []string, error) {
	repo := registryrepo.New()
	m, err := repo.GetBy(&registrydata.QueryRequest{Id: id})
	if err != nil {
		return nil, nil, nil, err
	}
	bindings, err := registryrepo.NewEngineBind().ListByRegistryIDs([]uint{id})
	if err != nil {
		return nil, nil, nil, err
	}
	return m, registryBoundEndpoints(bindings[id]), bindings[id], nil
}

// registryBoundEndpoints 绑定为空时回落到当前默认引擎，保证旧仓库仍可检测。
func registryBoundEndpoints(bound []string) []string {
	if len(bound) > 0 {
		return bound
	}
	defaultEndpoint, _, err := ResolveEndpoint()
	if err != nil || strings.Compare(defaultEndpoint, ``) == 0 {
		return []string{}
	}
	return []string{defaultEndpoint}
}

// checkRegistryAtTargets 执行一次检测并回写结果。
func (s *Service) checkRegistryAtTargets(m *registrydata.Registry, endpoints, bound []string) (*RegistryItem, error) {
	networkStatus, networkMessage := probeRegistryNetwork(m.Protocol, m.URL)
	authStatus, authMessage := s.checkRegistryAuth(m, networkStatus, endpoints)
	if err := registryrepo.New().UpdateCheckStatus(&registrydata.UpdateCheckStatusParams{
		Id:             m.Id,
		NetworkStatus:  networkStatus,
		NetworkMessage: networkMessage,
		AuthStatus:     authStatus,
		AuthMessage:    authMessage,
	}); err != nil {
		return nil, err
	}
	m.NetworkStatus, m.NetworkMessage = networkStatus, networkMessage
	m.AuthStatus, m.AuthMessage = authStatus, authMessage
	item := newRegistryItem(m)
	item.Engines = bound
	return item, nil
}

// TestRegistry 测试未保存（或编辑中）的仓库配置；不写数据库、不落凭据。
//
// id 仅用于编辑场景：密码留空时复用该仓库已保存的密文密码。
func (s *Service) TestRegistry(id uint, in *RegistryInput) (*RegistryTestResult, error) {
	return s.TestRegistryAt(id, in, ``)
}

// TestRegistryAt 测试未保存配置在指定引擎上的登录；endpoint 为空时测试所有
// 表单绑定的引擎（未绑定则测试默认引擎）。
func (s *Service) TestRegistryAt(id uint, in *RegistryInput, endpoint string) (*RegistryTestResult, error) {
	if err := normalizeRegistryEndpoint(in); err != nil {
		return nil, err
	}
	engines, err := normalizeRegistryEngines(in.Engines)
	if err != nil {
		return nil, err
	}
	password, err := s.registryProbePassword(id, in)
	if err != nil {
		return nil, err
	}
	networkStatus, networkMessage := probeRegistryNetwork(in.Protocol, in.URL)
	endpoints := registryBoundEndpoints(engines)
	if strings.Compare(strings.TrimSpace(endpoint), ``) != 0 {
		endpoints = []string{endpoint}
	}
	authStatus, authMessage := registryAuthResults(registryAuthResultsParams{
		auth: in.Auth, username: in.Username, endpoints: endpoints, networkStatus: networkStatus,
		login: func(target string) string {
			return s.registryLoginCredentialsAt(target, in.URL, in.Username, password)
		},
	})
	return &RegistryTestResult{
		NetworkStatus:  networkStatus,
		NetworkMessage: networkMessage,
		AuthStatus:     authStatus,
		AuthMessage:    authMessage,
	}, nil
}

// registryProbePassword 解析连接测试所需密码：新密码优先，编辑场景可复用
// 已落库密文；新增认证仓库未填密码时直接拒绝。
func (s *Service) registryProbePassword(id uint, in *RegistryInput) (string, error) {
	if !in.Auth {
		return ``, nil
	}
	if strings.Compare(in.Password, ``) != 0 {
		return in.Password, nil
	}
	if id == 0 {
		return ``, fmt.Errorf(`%w: 启用认证时密码不能为空`, ErrRegistryInvalidInput)
	}
	m, err := registryrepo.New().GetBy(&registrydata.QueryRequest{Id: id})
	if err != nil {
		return ``, err
	}
	if !m.Auth {
		return ``, fmt.Errorf(`%w: 原仓库未启用认证，请填写密码后测试`, ErrRegistryInvalidInput)
	}
	password, derr := secret.Decrypt(m.Password, secret.ContextRegistryCredential)
	if derr != nil || strings.Compare(password, ``) == 0 {
		return ``, fmt.Errorf(`%w: 仓库密码缺失或解密失败，请重新填写密码`, ErrRegistryInvalidInput)
	}
	return password, nil
}

// checkRegistryAuth 认证仓库的登录检测；网络不可达时不调用 daemon /auth。
func (s *Service) checkRegistryAuth(m *registrydata.Registry, networkStatus registrydata.CheckStatus, endpoints []string) (registrydata.CheckStatus, string) {
	if !m.Auth {
		return registryAuthResults(registryAuthResultsParams{
			auth: false, endpoints: endpoints, networkStatus: networkStatus,
		})
	}
	password, err := secret.Decrypt(m.Password, secret.ContextRegistryCredential)
	if err != nil || strings.Compare(password, ``) == 0 {
		return registrydata.StatusFail, `仓库密码缺失或解密失败，请重新编辑保存`
	}
	return registryAuthResults(registryAuthResultsParams{
		auth: true, username: m.Username, endpoints: endpoints, networkStatus: networkStatus,
		login: func(target string) string {
			return s.registryLoginCredentialsAt(target, m.URL, m.Username, password)
		},
	})
}

// registryAuthResultsParams 逐引擎登录校验的入参。
type registryAuthResultsParams struct {
	auth          bool
	username      string
	endpoints     []string
	networkStatus registrydata.CheckStatus
	login         func(string) string
}

// registryAuthResults 汇总各引擎的登录校验：全部通过才算成功，失败信息逐条列出。
func registryAuthResults(in registryAuthResultsParams) (registrydata.CheckStatus, string) {
	if !in.auth {
		return registrydata.StatusNotRequired, `匿名仓库，无需登录`
	}
	if strings.Compare(strings.TrimSpace(in.username), ``) == 0 {
		return registrydata.StatusFail, `仓库用户名缺失，请重新编辑保存`
	}
	if in.networkStatus != registrydata.StatusSuccess {
		return registrydata.StatusFail, `网络访问失败，未执行登录认证`
	}
	if len(in.endpoints) == 0 {
		return registrydata.StatusFail, `没有可用的 Docker 兼容引擎，未执行登录认证`
	}
	failures := make([]string, 0, len(in.endpoints))
	for _, endpoint := range in.endpoints {
		if message := in.login(endpoint); strings.Compare(message, ``) != 0 {
			failures = append(failures, registryEndpointLabel(endpoint)+`: `+message)
		}
	}
	if len(failures) == 0 {
		return registrydata.StatusSuccess,
			fmt.Sprintf(`登录认证通过（%d 个引擎）`, len(in.endpoints))
	}
	return registrydata.StatusFail, strings.Join(failures, `；`)
}

// registryEndpointLabel 用引擎类型 + 端点标识一次检测的目标，便于排障。
func registryEndpointLabel(endpoint string) string {
	kind := containersettings.DetectRuntimeKind(endpoint)
	label := containersettings.KindLabel(kind)
	if strings.Compare(strings.TrimSpace(label), ``) == 0 {
		label = kind
	}
	return label + `(` + endpoint + `)`
}

// CheckAllRegistries 检测全部镜像仓库；返回成功 / 失败数量。
//
// 定时检测入口；单个仓库失败只影响自身状态。成功要求网络可达且登录通过
// （匿名仓库无需登录）。
func (s *Service) CheckAllRegistries() (int, int) {
	rows, err := registryrepo.New().List(nil)
	if err != nil {
		return 0, 0
	}
	ok, fail := 0, 0
	for _, m := range rows {
		item, err := s.CheckRegistry(m.Id)
		if err != nil || item == nil ||
			item.NetworkStatus != registrydata.StatusSuccess ||
			(item.AuthStatus != registrydata.StatusSuccess && item.AuthStatus != registrydata.StatusNotRequired) {
			fail++
			continue
		}
		ok++
	}
	return ok, fail
}

// registryLoginCredentials 通过 daemon /auth 校验凭据；返回空串表示成功，否则为失败原因。
//
// 注意：/auth 只校验，不会持久化到 daemon 的 config.json；真正拉取时
// 仍需由 registry_auth.go 生成 X-Registry-Auth 头，两者缺一不可。
func (s *Service) registryLoginCredentialsAt(endpoint, url, username, password string) string {
	cli, err := NewClientAt(endpoint)
	if err != nil {
		return `连接 Docker 引擎失败: ` + err.Error()
	}
	defer func() { _ = cli.Close() }()
	ctx, cancel := withTimeout(queryTimeout)
	defer cancel()
	if _, err := cli.RegistryLogin(ctx, client.RegistryLoginOptions{
		Username:      username,
		Password:      password,
		ServerAddress: url,
	}); err != nil {
		return fmt.Sprintf(`登录校验失败（%s）: %v`, url, err)
	}
	return ``
}

// probeRegistryNetwork 探测仓库 /v2/ 端点，返回访问状态与说明。
func probeRegistryNetwork(protocol registrydata.Protocol, url string) (registrydata.CheckStatus, string) {
	// 经 httpx 走面板「代理地址」设置（registry 可能为境外仓库）
	httpClient := httpx.Client(registryPingTimeout)
	resp, err := httpClient.Get(string(protocol) + `://` + url + `/v2/`)
	if err != nil || resp == nil {
		return registrydata.StatusFail, fmt.Sprintf(`探测失败（%s）: %v`, url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	// 2xx = 端点可达；401 = 端点可达但要求认证（匿名拉取可能受限）
	if resp.StatusCode == http.StatusUnauthorized {
		return registrydata.StatusSuccess, fmt.Sprintf(`HTTP %d，端点可达（要求登录）`, resp.StatusCode)
	}
	if resp.StatusCode/100 == 2 {
		return registrydata.StatusSuccess, fmt.Sprintf(`HTTP %d，端点可达`, resp.StatusCode)
	}
	return registrydata.StatusFail, fmt.Sprintf(`探测返回异常状态码 %d（%s）`, resp.StatusCode, url)
}
