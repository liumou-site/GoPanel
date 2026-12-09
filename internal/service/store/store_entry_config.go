// store_entry_config.go 索引条目的「应用配置注册类型」与远端描述地址归一化。
//
// index.toml 的 file 有两种来源：商店仓库内的相对路径，或应用仓库里的
// 自注册描述文件绝对地址。config_type 让商店作者显式声明来源，避免把
// 绝对地址误写成相对路径；auto（默认）仍按地址前缀自动判断。
//
// 浏览器里复制的 CNB 文件地址通常是 /-/blob/<分支>/<文件> 页面，直接
// HTTP 拉取只会得到 HTML 外壳；这里统一换算为 /-/git/raw/<分支>/<文件>。
// GitHub / GitLab / Gitee 的网页地址同样按各自 raw 规则换算。
package service

import (
	"fmt"
	"net/url"
	"strings"
)

// 应用配置注册类型（index.toml 的 config_type）。
const (
	storeConfigTypeAuto       = `auto`       // 根据 file 自动判断（默认）
	storeConfigTypeStore      = `store`      // 描述随商店仓库维护，file 必须是相对路径
	storeConfigTypeRepository = `repository` // 描述由应用仓库自注册，file 必须是绝对地址
)

// storeEntryConfigFile 解析索引条目的描述文件地址，并按 config_type 校验来源。
func storeEntryConfigFile(entry StoreEntry) (string, error) {
	file := strings.TrimSpace(entry.File)
	if strings.Compare(file, ``) == 0 {
		file = strings.TrimSpace(entry.Ident) + `.toml`
	}
	switch strings.ToLower(strings.TrimSpace(entry.ConfigType)) {
	case ``, storeConfigTypeAuto:
		return file, nil
	case storeConfigTypeStore:
		if isStoreRemoteURL(file) {
			return ``, fmt.Errorf(`应用 %s 的 config_type=store，file 不能是绝对地址：%s`,
				storeEntryLabel(entry), file)
		}
		return file, nil
	case storeConfigTypeRepository:
		if !isStoreRemoteURL(file) {
			return ``, fmt.Errorf(`应用 %s 的 config_type=repository，file 必须是应用仓库描述文件的绝对地址：%s`,
				storeEntryLabel(entry), file)
		}
		return file, nil
	default:
		return ``, fmt.Errorf(`应用 %s 的 config_type=%q 不受支持（可选 auto/store/repository）`,
			storeEntryLabel(entry), entry.ConfigType)
	}
}

// normalizeStoreConfigURL 把代码托管平台的网页文件地址换算为原始内容地址。
//
// 只处理明确可识别的平台形态；认不出时原样返回，避免误改普通静态直链。
// 查询串与锚点在原始内容请求中没有意义，统一丢弃。
func normalizeStoreConfigURL(raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || strings.Compare(u.Host, ``) == 0 || (strings.Compare(u.Scheme, `http`) != 0 && strings.Compare(u.Scheme, `https`) != 0) {
		return raw
	}
	host := strings.ToLower(u.Hostname())
	path := u.Path
	switch {
	case strings.Compare(host, `cnb.cool`) == 0 || strings.HasSuffix(host, `.cnb.cool`):
		path = replaceStorePathMarker(path, `/-/blob/`, `/-/git/raw/`)
		path = replaceStorePathMarker(path, `/-/raw/`, `/-/git/raw/`)
	case strings.Compare(host, `github.com`) == 0 || strings.Compare(host, `www.github.com`) == 0:
		if rawPath, ok := githubRawContentPath(path); ok {
			u.Host = `raw.githubusercontent.com`
			path = rawPath
		}
	case strings.Compare(host, `gitlab.com`) == 0 || strings.HasSuffix(host, `.gitlab.com`):
		path = replaceStorePathMarker(path, `/-/blob/`, `/-/raw/`)
	case strings.Compare(host, `gitee.com`) == 0 || strings.HasSuffix(host, `.gitee.com`):
		path = replaceStorePathMarker(path, `/blob/`, `/raw/`)
	default:
		return raw
	}
	u.Path = path
	u.RawQuery = ``
	u.Fragment = ``
	return u.String()
}

// replaceStorePathMarker 替换路径中的平台文件页标记；不存在时原样返回。
func replaceStorePathMarker(path, marker, replacement string) string {
	idx := strings.Index(path, marker)
	if idx < 0 {
		return path
	}
	return path[:idx] + replacement + path[idx+len(marker):]
}

// githubRawContentPath 把 github.com/<owner>/<repo>/(blob|raw)/<ref>/<path>
// 换算为 raw.githubusercontent.com 的路径；不是文件页形态时返回 false。
func githubRawContentPath(path string) (string, bool) {
	segs := strings.Split(strings.Trim(path, `/`), `/`)
	if len(segs) < 5 || (strings.Compare(segs[2], `blob`) != 0 && strings.Compare(segs[2], `raw`) != 0) {
		return ``, false
	}
	owner, repo, ref := segs[0], segs[1], segs[3]
	if strings.Compare(owner, ``) == 0 || strings.Compare(repo, ``) == 0 || strings.Compare(ref, ``) == 0 {
		return ``, false
	}
	return `/` + owner + `/` + repo + `/` + ref + `/` + strings.Join(segs[4:], `/`), true
}
