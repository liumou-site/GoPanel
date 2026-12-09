// store_repo_tags_image_pages.go Registry v2 tags/list 的分页取全量。
//
// 背景（2026-11-24 用户实测）：registry 的 tags/list 只按**字典序**返回分页，
// 首请求带 n=100 时拿到的是字典序最前面的一段（nginx 的 `1`、`1-alpine`、
// `1-alpine3.17` …），最新版本（`1.30.x`）排在字典序靠后、根本不在首页里。
// 于是本地按版本排序后「最新 3 个」变成了 `1.13` 这类老版本——商店设置的
// 版本展示数量看起来没生效，实质是取数不完整。
//
// 修复口径：按 Link 响应头的 rel="next" 一路跟随分页，累积到全部 tag 后再
// 排序截断；单页容量放大到 1000（多数镜像站会直接返回全量、不带 Link），
// 并用「最多页数 + tag 总量」双重上限兜底，避免超大仓库把请求拖成几十页。
package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

const (
	// storeImageV2PageSize tags/list 单页容量：镜像站实测 n=5000 时会一次性
	// 返回全量（nginx 1409 个），官方 registry 则按上限回一页 + Link
	storeImageV2PageSize = 1000
	// storeImageV2MaxPages 最多跟随的分页数（防止超大仓库把一次取数拖成几十页）
	storeImageV2MaxPages = 10
	// storeImageV2MaxTags 累积 tag 数上限（与页数上限共同兜底）
	storeImageV2MaxTags = 10000
)

// storeImageV2ListTags 分页取全量 tag 名称：匿名首访失败时按 401 挑战换令牌
// 后重试，后续页沿用同一令牌。
func storeImageV2ListTags(ctx context.Context, base, host, path string) ([]string, error) {
	next := fmt.Sprintf(`%s/v2/%s/tags/list?n=%d`, strings.TrimSuffix(base, `/`), path, storeImageV2PageSize)
	token := ``
	all := make([]string, 0, storeImageV2PageSize)
	for page := 0; page < storeImageV2MaxPages && strings.Compare(next, ``) != 0; page++ {
		body, resp, err := storeImageV2Get(ctx, next, token)
		if err != nil {
			if strings.Compare(token, ``) == 0 && isStoreImageV2AuthChallenge(resp) {
				// 首次匿名被挑战：换令牌后重试同一页（镜像站把 realm 指回自身时同样走通）
				token, err = storeImageV2ChallengeToken(ctx, host, resp, err)
				if err != nil {
					return nil, err
				}
				body, _, err = storeImageV2Get(ctx, next, token)
			}
			if err != nil {
				return nil, err // 网络错误 / 404 / 令牌失效：原样返回
			}
		}
		link := ``
		if resp != nil {
			link = resp.Link
		}
		names, link, perr := parseStoreImageV2Page(body, link)
		if perr != nil {
			return nil, perr
		}
		all = append(all, names...)
		if len(all) >= storeImageV2MaxTags {
			return all[:storeImageV2MaxTags], nil
		}
		next = storeImageV2NextURL(base, link)
	}
	return all, nil
}

// isStoreImageV2AuthChallenge 是否可识别的 Bearer 认证挑战（其它错误不换令牌）。
func isStoreImageV2AuthChallenge(resp *storeImageV2Response) bool {
	return resp != nil && resp.StatusCode == http.StatusUnauthorized && strings.Compare(resp.WWWAuthenticate, ``) != 0
}

// storeImageV2ChallengeToken 按 401 挑战换 Bearer 令牌；realm 缺失或换取失败时
// 报错文案保持与单页取数时代一致（用户据此判断镜像站配置问题）。
func storeImageV2ChallengeToken(ctx context.Context, host string, resp *storeImageV2Response, cause error) (string, error) {
	wwwAuthenticate := ``
	if resp != nil {
		wwwAuthenticate = resp.WWWAuthenticate
	}
	challenge := parseStoreImageV2Challenge(wwwAuthenticate)
	if strings.Compare(challenge.Realm, ``) == 0 {
		return ``, fmt.Errorf(`镜像仓库要求认证但未提供可识别的令牌挑战（%s）`, wwwAuthenticate)
	}
	token, err := storeImageV2Token(ctx, host, challenge)
	if err != nil {
		return ``, fmt.Errorf(`获取镜像仓库访问令牌失败：%w（原始错误：%w）`, err, cause)
	}
	return token, nil
}

// parseStoreImageV2Page 解析一页 tags/list 响应，返回本页 tag 名称与 Link 头原文。
func parseStoreImageV2Page(body []byte, link string) ([]string, string, error) {
	var payload struct {
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, ``, fmt.Errorf(`解析 tags/list 响应失败: %w`, err)
	}
	names := make([]string, 0, len(payload.Tags))
	for _, name := range payload.Tags {
		if name = strings.TrimSpace(name); strings.Compare(name, ``) != 0 {
			names = append(names, name)
		}
	}
	return names, link, nil
}

// storeImageV2NextURL 从 Link 头里取 rel="next" 的下一页地址并补成绝对地址
// （registry 返回的是 `/v2/…?last=…&n=…` 相对路径）；没有下一页返回空串。
func storeImageV2NextURL(base, link string) string {
	target := storeImageV2NextLink(link)
	if strings.Compare(target, ``) == 0 {
		return ``
	}
	parsed, err := url.Parse(target)
	if err != nil {
		return ``
	}
	if parsed.IsAbs() {
		return target
	}
	root, rerr := url.Parse(strings.TrimSuffix(base, `/`))
	if rerr != nil {
		return ``
	}
	return root.ResolveReference(parsed).String()
}

// storeImageV2NextLink 取 Link 头中 rel="next" 的尖括号地址；同头里可能还
// 带 rel="prev"，只认 next。
func storeImageV2NextLink(link string) string {
	for _, part := range strings.Split(link, `,`) {
		part = strings.TrimSpace(part)
		start, end := strings.Index(part, `<`), strings.Index(part, `>`)
		if start < 0 || end <= start {
			continue
		}
		params := strings.ToLower(part[end+1:])
		if strings.Contains(params, `rel="next"`) || strings.Contains(params, `rel=next`) {
			return strings.TrimSpace(part[start+1 : end])
		}
	}
	return ``
}
