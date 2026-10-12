// store_repo_url.go 仓库源内的地址换算。
//
// 应用商店的元数据分散在两处：仓库源（index.toml 所在仓库）与应用描述文件
// （app.toml / 自注册的 GoPanel.toml）。要让界面上这些位置**可点开**，
// 就得把「仓库源 + 仓库内相对路径」或「描述文件原始地址」换算成浏览器能打开的地址，
// 规则统一收口在这里：
//
//   - 仓库主页：`<仓库>/-/git/raw/<分支>/<路径>` → `<仓库>`；
//   - 仓库内文件：`<仓库>/-/git/raw/<分支>/<路径>`（cnb 的 /-/raw/ 只返回网页外壳，
//     统一走 git/raw）。
package service

import (
	"net/url"
	"strings"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
)

// storeRepoHomeFromURL 把「原始文件地址」换算为所在仓库主页。
//
// 只识别与商店仓库地址一致的平台路径形态：`<仓库>/-/git/raw/<分支>/<路径>`。
// 认不出形态时返回空串，由调用方退回原地址（宁可给出文件地址，也不猜错站点）。
func storeRepoHomeFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == `` {
		return ``
	}
	path := strings.TrimRight(u.Path, `/`)
	marker := `/-/git/raw/`
	idx := strings.Index(path, marker)
	if idx <= 0 {
		return ``
	}
	// marker 之后依次是分支与仓库内路径；只有两者都在时才认定为仓库内文件地址，
	// 缺少仓库内路径（如 .../-/git/raw/main）时认不出形态，返回空串
	rest := path[idx+len(marker):]
	branch, file, ok := strings.Cut(rest, `/`)
	if !ok || branch == `` || file == `` {
		return ``
	}
	u.Path = path[:idx]
	u.RawQuery = ``
	u.Fragment = ``
	return strings.TrimRight(u.String(), `/`)
}

// storeRepoRawURL 把仓库源内的相对文件路径拼成可直接访问的绝对地址。
//
// 远端仓库源按 `/-/git/raw/<分支>/<路径>` 拼装（cnb 的 raw 只返回网页外壳，
// 统一走 git/raw）；本地目录源无对外地址，返回空串。
func storeRepoRawURL(repo *storedata.Repo, file string) string {
	if repo == nil || !repo.IsRemote() {
		return ``
	}
	if !strings.HasSuffix(strings.ToLower(file), `.toml`) {
		return ``
	}
	base := strings.TrimRight(storeRepoBaseURL(repo), `/`)
	if base == `` {
		return ``
	}
	branch := strings.Trim(strings.TrimSpace(repo.Branch), `/`)
	if branch == `` {
		branch = `main`
	}
	return base + `/-/git/raw/` + branch + `/` + strings.TrimPrefix(file, `./`)
}

// storeRepoBaseURL 仓库源的仓库主页（去掉索引文件名与查询串）。
//
// 仓库地址可能直接写到索引文件（`.../store/index.toml`），拼装仓库内路径前
// 需要退到所在目录；其余情况原样返回。
func storeRepoBaseURL(repo *storedata.Repo) string {
	raw := strings.TrimSpace(repo.IndexURLRaw())
	if raw == `` {
		return ``
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == `` {
		return raw
	}
	if strings.HasSuffix(strings.ToLower(u.Path), `.toml`) {
		u.Path = strings.TrimSuffix(u.Path, `/index.toml`)
		if u.Path == `` {
			return ``
		}
	}
	u.RawQuery = ``
	u.Fragment = ``
	return u.String()
}

// repoFileURL 应用描述文件的地址（用于「去仓库看原文」跳转）。
//
// 自注册方式直接就是登记时的绝对地址；仓库内相对路径按仓库源拼装；
// 本地目录源没有对外地址，返回空串（前端据此只提示路径，不给链接）。
func (s *StoreService) repoFileURL(app *storedata.App) string {
	if app == nil {
		return ``
	}
	if url := strings.TrimSpace(app.LastAppURL); isStoreRemoteURL(url) {
		return url
	}
	file := strings.TrimSpace(app.File)
	if file == `` {
		return ``
	}
	if isStoreRemoteURL(file) {
		return file
	}
	return storeRepoRawURL(s.repoByKey(app.RepoKey), file)
}
