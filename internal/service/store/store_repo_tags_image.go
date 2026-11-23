// store_repo_tags_image.go Docker 应用的镜像 tag 取数（唯一版本来源）。
//
// 口径（2026-11-21 用户拍板）：Docker 应用的版本检查只认**镜像标签**——
// 应用声明了哪些镜像，就到对应镜像仓库查 tags/list，项目 Git tag 完全不参与
// （镜像被清理时仓库 tag 还在，Git tag 会给出拉不到的版本）。二进制应用仍走
// 项目 Git tag（storeAppVersionTags 分流）。
//
// 取数链路（storeAppImageTags，逐镜像尝试，首个成功即返回）：
//  1. CNB 制品库镜像走 OpenAPI（storeAppRegistryTags，配置访问令牌后私有镜像可读）；
//  2. 标准 Docker Registry v2 兜底：GET /v2/<name>/tags/list，命中 401 时按
//     WWW-Authenticate 挑战换 Bearer 令牌重试——公开镜像匿名可读（未配置令牌的
//     CNB 公开镜像同样走通），Docker Hub / GHCR 等非 CNB 镜像源也统一走这里。
//     其中 Docker Hub 的国内网络适配（默认面板加速站点优先、直连兜底，优先方式
//     见商店设置；CNB 等国内平台始终直连）见 store_repo_tags_mirror.go。
//
// 整条链路失败一律返回错误由调用方降级（安装继续使用应用注册版本），不阻断安装。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"cnb.cool/liumou178/GoPanel/internal/pkg/httpx"
)

// storeImageV2FetchTimeout 一次标准 v2 取数（tags/list + 挑战换令牌 + 重试）
// 的整体超时：镜像仓库不可达时尽快失败由调用方降级，不拖住安装计划等操作。
const storeImageV2FetchTimeout = 12 * time.Second

// storeAppImageTags 应用镜像 tag 取数入口：按应用声明的镜像逐个查询，
// 返回首个查到 tag 的镜像结果；全部失败时聚合原因返回错误。
func storeAppImageTags(spec *StoreAppSpec, repoSlug string) (*StoreRepoTagsResult, error) {
	if spec == nil {
		return nil, fmt.Errorf(`应用描述为空`)
	}
	reasons := make([]string, 0, 2)
	// CNB 制品库 OpenAPI 优先：配置令牌后私有镜像同样可读，且带推送时间排序
	if storeSpecHasCNBRegistryImage(spec) {
		result, err := storeRegistryTagFetcher(spec, repoSlug)
		switch {
		case err != nil:
			reasons = append(reasons, err.Error())
		case result != nil:
			return result, nil
		default:
			reasons = append(reasons, `CNB 制品库 OpenAPI 未返回结果`)
		}
	}
	// 标准 Registry v2 兜底：公开镜像匿名可读（CNB 未配置令牌的公开镜像、
	// Docker Hub / GHCR 等其它镜像源），不再拿项目 Git tag 顶替
	for _, image := range storeSpecRegistryImages(spec) {
		host, path, ok := storeImageRepo(image)
		if !ok {
			continue
		}
		result, err := storeImageV2TagFetcher(host, path)
		if err != nil {
			reasons = append(reasons, fmt.Sprintf(`镜像 %s：%v`, image, err))
			continue
		}
		if result == nil || len(result.Tags) == 0 {
			reasons = append(reasons, fmt.Sprintf(`镜像 %s 在仓库中暂无可用 tag`, image))
			continue
		}
		return result, nil
	}
	if len(reasons) == 0 {
		return nil, fmt.Errorf(`应用未声明可识别的镜像引用`)
	}
	return nil, fmt.Errorf(`%s`, strings.Join(reasons, `；`))
}

// fetchStoreImageV2TagsFrom 指定基址的一次标准 v2 取数：匿名请求 tags/list，
// 401 时按 WWW-Authenticate 挑战获取 Bearer 令牌重试（挑战 realm 是绝对地址，
// 经镜像站查询时令牌同样按镜像站返回的 realm 换取）。host 始终是镜像归属的
// registry（决定 CNB 访问令牌注入与结果标注），base 只是本次请求的入口；
// 入口候选的编排（Docker Hub 镜像站优先等）见 store_repo_tags_mirror.go。
func fetchStoreImageV2TagsFrom(base, host, path string) (*StoreRepoTagsResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), storeImageV2FetchTimeout)
	defer cancel()
	listURL := fmt.Sprintf(`%s/v2/%s/tags/list?n=%d`, base, path, storeTagFetchPageSize)
	body, resp, err := storeImageV2Get(ctx, listURL, ``)
	if err == nil {
		return parseStoreImageV2Tags(host, path, body)
	}
	if resp == nil || resp.StatusCode != http.StatusUnauthorized || resp.WWWAuthenticate == `` {
		return nil, err // 网络错误 / 404 等非认证问题：原样返回
	}
	challenge := parseStoreImageV2Challenge(resp.WWWAuthenticate)
	if challenge.Realm == `` {
		return nil, fmt.Errorf(`镜像仓库要求认证但未提供可识别的令牌挑战（%s）`, resp.WWWAuthenticate)
	}
	token, terr := storeImageV2Token(ctx, host, challenge)
	if terr != nil {
		return nil, fmt.Errorf(`获取镜像仓库访问令牌失败：%w（原始错误：%w）`, terr, err)
	}
	body, _, err = storeImageV2Get(ctx, listURL, token)
	if err != nil {
		return nil, err
	}
	return parseStoreImageV2Tags(host, path, body)
}

// storeImageV2BaseURL 镜像仓库的 v2 接口基址：Docker Hub 的 API 域名是
// registry-1.docker.io（docker.io 只负责网页与重定向，index/registry 别名同样
// 收敛到 API 域名），其余仓库（含带端口的私有仓库）直接用自身域名。
func storeImageV2BaseURL(host string) string {
	if storeIsDockerHubHost(host) {
		return `https://registry-1.docker.io`
	}
	return `https://` + strings.ToLower(strings.TrimSpace(host))
}

// storeImageV2Response 一次 v2 请求的状态与认证信息（body 读取失败时仍可判态）。
type storeImageV2Response struct {
	StatusCode      int
	WWWAuthenticate string
}

// storeImageV2Get 请求 v2 接口：与商店其它 tag 拉取同一套 UA 约定，超时由
// 调用方的整体 ctx 统一控制；token 非空时携带 Bearer 鉴权头；响应头（认证挑战）
// 随结果一并返回。
func storeImageV2Get(ctx context.Context, target, token string) ([]byte, *storeImageV2Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set(`User-Agent`, `GoPanel-Store/1.0`)
	req.Header.Set(`accept`, `application/json`)
	if token = strings.TrimSpace(token); token != `` {
		req.Header.Set(`Authorization`, `Bearer `+token)
	}
	resp, err := httpx.DefaultClient().Do(req)
	if err != nil || resp == nil {
		return nil, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	info := &storeImageV2Response{
		StatusCode:      resp.StatusCode,
		WWWAuthenticate: resp.Header.Get(`WWW-Authenticate`),
	}
	if resp.StatusCode != http.StatusOK {
		return nil, info, fmt.Errorf(`镜像仓库接口返回 HTTP %d`, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, info, err
	}
	return data, info, nil
}

// parseStoreImageV2Tags 解析 tags/list 响应（{"name":…,"tags":[…]}）
func parseStoreImageV2Tags(host, path string, body []byte) (*StoreRepoTagsResult, error) {
	var payload struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, fmt.Errorf(`解析 tags/list 响应失败: %w`, err)
	}
	tags := make([]StoreRepoTag, 0, len(payload.Tags))
	for _, name := range payload.Tags {
		if name = strings.TrimSpace(name); name != `` {
			tags = append(tags, StoreRepoTag{Name: name})
		}
	}
	platform := `registry`
	if isStoreCNBRegistryHost(host) {
		platform = `cnb`
	}
	return newStoreRepoTagsResult(`https://`+host+`/`+path, platform, storeTagSourceRegistry, tags), nil
}

// parseStoreImageV2Challenge 解析 WWW-Authenticate: Bearer realm="…"[,service="…"[,scope="…"]]
// 挑战参数（realm 缺失视为不可识别的挑战）。
func parseStoreImageV2Challenge(header string) storeImageV2Challenge {
	return storeImageV2Challenge{
		Realm:   storeImageV2ChallengeParam(header, `realm`),
		Service: storeImageV2ChallengeParam(header, `service`),
		Scope:   storeImageV2ChallengeParam(header, `scope`),
	}
}

// storeImageV2Challenge 一次 401 响应的 WWW-Authenticate 挑战参数。
type storeImageV2Challenge struct {
	Realm   string
	Service string
	Scope   string
}

// storeImageV2ChallengeParam 从 WWW-Authenticate 头里取 key="value" 参数
func storeImageV2ChallengeParam(header, key string) string {
	idx := strings.Index(strings.ToLower(header), strings.ToLower(key)+`="`)
	if idx < 0 {
		return ``
	}
	rest := header[idx+len(key)+2:]
	if end := strings.Index(rest, `"`); end >= 0 {
		return rest[:end]
	}
	return ``
}

// storeImageV2Token 按挑战参数换取 Bearer 访问令牌：CNB 镜像源携带面板配置的
// CNB 访问令牌（私有镜像授权），其余镜像源匿名换令牌（公开镜像可读）。
func storeImageV2Token(ctx context.Context, host string, challenge storeImageV2Challenge) (string, error) {
	params := url.Values{}
	if challenge.Service != `` {
		params.Set(`service`, challenge.Service)
	}
	if challenge.Scope != `` {
		params.Set(`scope`, challenge.Scope)
	}
	tokenURL := challenge.Realm
	if len(params) > 0 {
		tokenURL += `?` + params.Encode()
	}
	token := ``
	if isStoreCNBRegistryHost(host) {
		token = storeCNBToken()
	}
	body, _, err := storeImageV2Get(ctx, tokenURL, token)
	if err != nil {
		return ``, err
	}
	var payload struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return ``, fmt.Errorf(`解析令牌响应失败: %w`, err)
	}
	if payload.Token != `` {
		return payload.Token, nil
	}
	if payload.AccessToken != `` {
		return payload.AccessToken, nil
	}
	return ``, fmt.Errorf(`令牌响应未包含 token 字段`)
}
