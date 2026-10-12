// store_project_url.go 应用项目地址的派生规则。
//
// 应用卡片需要展示「项目地址」，但并非每个 app.toml 都会声明 repository
// （很多应用只声明 homepage，甚至两者都留空）。为避免卡片出现空白，
// 这里统一按优先级回退，并把结果作为独立字段回给前端：
//
//  1. repository —— 应用声明的源码 / 项目仓库（最贴近「项目地址」本意）；
//  2. homepage   —— 应用主页（官方站点、镜像主页等）；
//  3. 描述文件所在项目的仓库主页 —— 索引为应用自注册方式时，把该应用的
//     GoPanel.toml 原始地址换算为所在仓库主页（如
//     https://cnb.cool/owner/repo/-/git/raw/main/GoPanel.toml →
//     https://cnb.cool/owner/repo），点到就是应用项目主页，而不是一份 raw 文件；
//  4. 该应用的描述文件地址（拉取形式，自注册地址 / 仓库源内的相对路径）；
//  5. 应用所属仓库源地址（本地目录 / 远端索引地址）—— 兜底，至少能定位到来源仓库。
//
// 字段名与前端 StoreAppItem.project_url 一一对应。
package service

import (
	"strings"

	storedata "cnb.cool/liumou_site/Panel/GoPanel/internal/model/store"
)

// ProjectURL 计算应用的展示用项目地址（见文件头部的回退优先级）
func ProjectURL(app *storedata.App, repo *storedata.Repo) string {
	if app != nil {
		if url := firstNonEmptyURL(app.Repository, app.Homepage); url != `` {
			return url
		}
	}
	if app != nil && isStoreRemoteURL(app.LastAppURL) {
		// 自注册方式：LastAppURL 是描述文件绝对地址，优先换算为所在仓库主页
		raw := strings.TrimSpace(app.LastAppURL)
		if home := storeRepoHomeFromURL(raw); home != `` {
			return home
		}
		return raw
	}
	if app != nil {
		// 相对路径的描述文件：退回所属仓库源，拼出可直接拉取的绝对地址
		if file := strings.TrimSpace(app.File); file != `` && !strings.HasPrefix(file, `/`) {
			if raw := storeRepoRawURL(repo, file); raw != `` {
				return raw
			}
		}
	}
	if repo != nil {
		if url := firstNonEmptyURL(repo.URL, repo.IndexURL()); url != `` {
			return url
		}
	}
	return ``
}

// firstNonEmptyURL 返回第一个非空候选值（仅去掉首尾空白，不做链接格式校验）
func firstNonEmptyURL(values ...string) string {
	for _, v := range values {
		if trimmed := strings.TrimSpace(v); trimmed != `` {
			return trimmed
		}
	}
	return ``
}

// ProjectAuthor 应用的展示用作者 / 团队名称（缺省返回空串，由前端决定不外显）
func ProjectAuthor(app *storedata.App) string {
	if app == nil {
		return ``
	}
	return strings.TrimSpace(app.Author)
}

// ProjectAuthorURL 应用的展示用作者 / 团队主页。
//
// 取值与回退：
//  1. app.toml 的 author_url（规范字段，作者 / 团队主页本意）；
//  2. 自注册应用的描述文件所在仓库主页 —— 应用仓库通常就是作者的项目主页；
//  3. 若上面算出的地址与「项目地址」相同则不再重复给出（同一链接，避免卡片上
//     两个入口指向同一处），返回空串由前端只显示作者名。
//
// 认不出时返回空串，前端据此不给死链。
func ProjectAuthorURL(app *storedata.App, repo *storedata.Repo) string {
	if app == nil {
		return ``
	}
	candidates := []string{app.AuthorURL}
	if isStoreRemoteURL(app.LastAppURL) {
		candidates = append(candidates, storeRepoHomeFromURL(strings.TrimSpace(app.LastAppURL)))
	}
	duplicate := ProjectURL(app, repo)
	for _, raw := range candidates {
		url := strings.TrimSpace(raw)
		if url != `` && url != duplicate {
			return url
		}
	}
	return ``
}
