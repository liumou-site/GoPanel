// Params.go 应用商店域的内部传参（函数之间调用使用）。
package store

import "strings"

// RepoQueryRequest 仓库源列表查询参数
type RepoQueryRequest struct {
	ID      *uint   `json:"id" form:"id"`           // ID
	Name    *string `json:"name" form:"name"`       // 名称
	Key     *string `json:"key" form:"key"`         // 唯一 KEY
	Enabled *string `json:"enabled" form:"enabled"` // 启用

	LikeName string `json:"like_name" form:"like_name"` // 模糊名
	Page     int    `json:"page" form:"page"`           // 页
	Size     int    `json:"size" form:"size"`           // 大小
}

// Normalize 规范化分页参数
func (q *RepoQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
}

// StoreSortInstalls 按安装次数排序（统计端数据；未接统计端时排序不生效）
const StoreSortInstalls = `installs`

// StoreSortUpdated 按应用最后更新时间倒序（updated_at，新在前；同刻按名称升序）
const StoreSortUpdated = `updated`

// DefaultAppPageSize 应用市场默认单页条数（前端一行 5 个卡片，10 = 两行）
const DefaultAppPageSize = 10

// AppQueryRequest 商店应用列表查询参数
type AppQueryRequest struct {
	ID       *uint   `json:"id" form:"id"`             // ID
	Ident    *string `json:"ident" form:"ident"`       // 标识
	RepoKey  *string `json:"repo_key" form:"repo_key"` // 仓库键
	Category *string `json:"category" form:"category"` // 分类
	Type     *string `json:"type" form:"type"`         // 应用类型筛选（docker / binary）
	Channel  *string `json:"channel" form:"channel"`   // 版本类型筛选（stable / beta / dev）
	Arch     *string `json:"arch" form:"arch"`         // 架构筛选（仅返回支持该架构或未限制架构的应用）
	Author   *string `json:"author" form:"author"`     // 作者 / 团队名称筛选（精确匹配）
	// Upgradable 仅返回可升级的应用（已安装且商店版本更新；nil=不过滤）
	Upgradable *bool `json:"upgradable" form:"upgradable"`
	// Sort 排序方式：空 = 默认（名称）；installs = 按安装次数（数据来自统计端）；
	// updated = 按最后更新时间倒序（见 StoreSortUpdated）
	Sort string `json:"sort" form:"sort"`

	Keyword   string `json:"keyword" form:"keyword"` // 关键字
	Category2 string `json:"cate" form:"cate"`       // 分类2
	Page      int    `json:"page" form:"page"`       // 页
	Size      int    `json:"size" form:"size"`       // 大小
}

// Normalize 规范化分页与筛选参数（前端分类参数为 cate，缺省映射到 Category）
func (q *AppQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = DefaultAppPageSize
	}
	if (q.Category == nil || *q.Category == ``) && q.Category2 != `` {
		category := q.Category2
		q.Category = &category
	}
}

// MatchesKeyword 判断应用是否命中关键字（名称/标识/简介/标签）
func (q *AppQueryRequest) MatchesKeyword(m *App) bool {
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	if keyword == `` {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		m.Ident, m.Name, m.Summary, m.Tags, m.Category, m.Author,
	}, ` `))
	return strings.Contains(haystack, keyword)
}

// MatchesType 判断应用是否命中类型筛选（docker / binary；未筛选恒为 true）。
// 按落库列匹配：同步时 specToModel 已把解析后的 Type 写入 App.Type。
func (q *AppQueryRequest) MatchesType(m *App) bool {
	if q.Type == nil || strings.TrimSpace(*q.Type) == `` {
		return true
	}
	return strings.EqualFold(m.Type, strings.TrimSpace(*q.Type))
}

// InstalledQueryRequest 已安装应用查询参数
type InstalledQueryRequest struct {
	ID      *uint   `json:"id" form:"id"`           // ID
	Ident   *string `json:"ident" form:"ident"`     // 标识
	Keyword string  `json:"keyword" form:"keyword"` // 关键字（名称 / 标识模糊匹配）

	Page int `json:"page" form:"page"` // 页
	Size int `json:"size" form:"size"` // 大小
}

// Normalize 规范化分页参数
func (q *InstalledQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
}

// UninstallParams 卸载已安装应用的选项（handler 解析请求后传入 service）
type UninstallParams struct {
	ID               uint // 安装记录 ID
	Execute          bool // true=执行卸载，false=仅返回动作预览与关联资源清单
	DeleteVolumes    bool // 同时删除 compose 声明的数据卷（默认保留，重装可还原）
	DeleteImages     bool // 同时删除 compose 声明的镜像（仍被其他容器使用的自动保留，默认保留镜像）
	RemoveDir        bool // 同时删除应用安装目录（须在面板工作目录内，服务端强制校验）
	CleanupSites     bool // 级联删除关联网站（直挂应用上游的站点）
	CleanupUpstreams bool // 级联删除关联上游（app_ident 匹配；仍绑有未删网站的自动保留）
	CleanupNodes     bool // 级联删除关联后端节点（app_ident 匹配；仍被上游占用的自动保留）
}
