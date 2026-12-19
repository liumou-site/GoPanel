// download_source.go 在线升级的下载准入校验：部署方式与发布来源前缀。
// 地址只允许指向配置的发布来源及其经配置代理转发的形态，
// 避免面板被用作任意地址的下载器（SSRF / 落地任意文件）。
package upgrade

import (
	"fmt"
	"net/url"
	"path"
	"strings"
)

// ensureDownloadable 下载前的准入校验：部署方式与下载地址。
// 地址只允许指向配置的发布来源（站点 / 自定义下载前缀）及其经配置代理转发的形态，
// 避免面板被用作任意地址的下载器（SSRF / 落地任意文件）。
//
// 校验按 URL 解析后逐项比较（协议 + 主机 + 路径前缀），不做字符串前缀匹配：
// `前缀.evil.tld`、`host@evil.tld`、`前缀-xxx` 这类前缀相同而实际指向别处的
// 地址必须被拒绝（SEC-05）。
func (s *Service) ensureDownloadable(rawURL string) error {
	rawURL = strings.TrimSpace(rawURL)
	if strings.Compare(rawURL, ``) == 0 {
		return fmt.Errorf(`下载地址为空`)
	}
	if strings.Compare(s.method(), MethodBinary) != 0 {
		return fmt.Errorf(`当前部署方式不支持在线升级，请按提示使用其它方式`)
	}
	target, err := url.Parse(rawURL)
	if err != nil || strings.Compare(target.Host, ``) == 0 || target.User != nil {
		return fmt.Errorf(`下载地址格式非法`)
	}
	if !strings.EqualFold(target.Scheme, `https`) && !strings.EqualFold(target.Scheme, `http`) {
		return fmt.Errorf(`下载地址格式非法`)
	}
	targetPath := path.Clean(target.Path)
	for _, prefix := range s.allowedPrefixes() {
		if strings.Compare(prefix, ``) == 0 {
			continue
		}
		base, perr := url.Parse(prefix)
		if perr != nil || strings.Compare(base.Host, ``) == 0 {
			continue
		}
		if !strings.EqualFold(target.Scheme, base.Scheme) || !strings.EqualFold(target.Host, base.Host) {
			continue
		}
		basePath := strings.TrimRight(path.Clean(base.Path), `/`)
		if !strings.HasPrefix(targetPath, basePath+`/`) {
			continue
		}
		return nil
	}
	return fmt.Errorf(`下载地址不在允许的发布来源内`)
}

// allowedPrefixes 允许的下载地址前缀（按实际拼接结果推导，避免误放行）
func (s *Service) allowedPrefixes() []string {
	prefixes := []string{s.releaseBasePrefix()}
	if strings.Compare(s.cfg.Proxy, ``) != 0 {
		prefixes = append(prefixes, s.proxiedPrefix(s.releaseBasePrefix()))
	}
	return prefixes
}

// releaseBasePrefix 发布来源的下载地址前缀（升级包在 `<前缀>/<标签>/<附件名>`）。
// 默认前缀不带尾斜杠：之前取 DownloadURL("", "") 会得到 `.../releases/download//`，
// 再接 `/dev/<附件>` 拼出双斜杠路径，发布服务器对它返回 HTTP 400（2026-10-01 线上实测）。
func (s *Service) releaseBasePrefix() string {
	if base := strings.TrimRight(s.cfg.DownloadBase, `/`); strings.Compare(base, ``) != 0 {
		return base
	}
	return s.cfg.Endpoints().DownloadBaseURL()
}

// proxiedPrefix 按「前缀式代理」规则把目标地址拼成实际请求地址：
// <代理前缀>/<目标地址>（gh-proxy 形态）。生成端与准入校验端共用，避免两处
// 各拼一遍、拼法漂移导致自家生成的地址过不了自己的校验。
func (s *Service) proxiedPrefix(target string) string {
	if strings.Compare(s.cfg.Proxy, ``) == 0 {
		return target
	}
	return strings.TrimRight(s.cfg.Proxy, `/`) + `/` + target
}

// assetNameFromURL 取下载地址中的附件名（也是解包时定位包内文件的依据）
func assetNameFromURL(url string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(url), `/`)
	if index := strings.LastIndex(trimmed, `/`); index >= 0 {
		return trimmed[index+1:]
	}
	return trimmed
}
