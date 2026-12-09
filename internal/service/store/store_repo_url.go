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
	"os"
	"path/filepath"
	"strings"
	"time"

	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// storeRepoHomeFromURL 把「原始文件地址」换算为所在仓库主页。
//
// 只识别与商店仓库地址一致的平台路径形态：`<仓库>/-/git/raw/<分支>/<路径>`。
// 认不出形态时返回空串，由调用方退回原地址（宁可给出文件地址，也不猜错站点）。
func storeRepoHomeFromURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || strings.Compare(u.Host, ``) == 0 {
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
	if !ok || strings.Compare(branch, ``) == 0 || strings.Compare(file, ``) == 0 {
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
	if strings.Compare(base, ``) == 0 {
		return ``
	}
	branch := strings.Trim(strings.TrimSpace(repo.Branch), `/`)
	if strings.Compare(branch, ``) == 0 {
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
	if strings.Compare(raw, ``) == 0 {
		return ``
	}
	u, err := url.Parse(raw)
	if err != nil || strings.Compare(u.Host, ``) == 0 {
		return raw
	}
	if strings.HasSuffix(strings.ToLower(u.Path), `.toml`) {
		u.Path = strings.TrimSuffix(u.Path, `/index.toml`)
		if strings.Compare(u.Path, ``) == 0 {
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
	if strings.Compare(file, ``) == 0 {
		return ``
	}
	if isStoreRemoteURL(file) {
		return file
	}
	return storeRepoRawURL(s.repoByKey(app.RepoKey), file)
}

// storeRepoBranchLabel 返回仓库源实际使用的分支（未填写时取缺省分支），仅用于日志展示。
func storeRepoBranchLabel(repo *storedata.Repo) string {
	if repo == nil {
		return defaultStoreBranch
	}
	branch := strings.TrimSpace(repo.Branch)
	if strings.Compare(branch, ``) == 0 {
		return defaultStoreBranch
	}
	return branch
}

// storeRepoFileLabel 返回仓库源中某文件的读取地址（远端 URL 或本地路径），仅用于日志展示。
// 与 fetchStoreFileContext 的地址换算保持一致，超时时可直接看出卡在哪个文件。
func storeRepoFileLabel(repo *storedata.Repo, rel string) string {
	if isStoreRemoteURL(rel) {
		return rel
	}
	if repo == nil {
		return rel
	}
	if repo.IsRemote() {
		return resolveStoreRemoteURL(repo.IndexURL(), repo.Branch, rel)
	}
	dir, err := filepath.Abs(strings.TrimRight(strings.TrimSpace(repo.URL), `/`))
	if err != nil {
		return repo.URL
	}
	if strings.Compare(rel, ``) == 0 {
		return filepath.Join(dir, storeIndexFile)
	}
	return filepath.Join(dir, filepath.FromSlash(rel))
}

// storeEntryLabel 返回索引条目的日志名称（优先 ident，其次展示名，最后描述文件名）。
func storeEntryLabel(entry StoreEntry) string {
	for _, value := range []string{entry.Ident, entry.Name, entry.File} {
		if label := strings.TrimSpace(value); strings.Compare(label, ``) != 0 {
			return label
		}
	}
	return `未命名应用`
}

// isStoreRemoteURL 判断索引条目是否为应用自注册文件的绝对地址
func isStoreRemoteURL(value string) bool {
	lower := strings.ToLower(strings.TrimSpace(value))
	return strings.HasPrefix(lower, `http://`) || strings.HasPrefix(lower, `https://`)
}

// storeFileModTime 读取文件修改时间（失败返回零值，不阻断同步）
func storeFileModTime(file string) time.Time {
	info, err := os.Stat(file)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
