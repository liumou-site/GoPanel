// Params.go 应用商店域的内部传参（函数之间调用使用）。
package store

import (
	"strings"

	"cnb.cool/liumou178/GoPanel/internal/model/pagination"
)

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
	q.Size = pagination.ClampSize(q.Size, 20)
}

// CheckoutSource 仓库浅克隆来源（地址、分支与仓库内子目录）。
type CheckoutSource struct {
	URL    string
	Branch string
	Subdir string
}

// CheckoutRepoParams 仓库浅克隆参数。
type CheckoutRepoParams struct {
	Repo   *Repo
	Source CheckoutSource
	Root   string
	Logf   func(format string, args ...any)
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
	q.Size = pagination.ClampSize(q.Size, DefaultAppPageSize)
	if (q.Category == nil || strings.Compare(*q.Category, ``) == 0) && strings.Compare(q.Category2, ``) != 0 {
		category := q.Category2
		q.Category = &category
	}
}

// MatchesKeyword 判断应用是否命中关键字（名称/标识/简介/标签/分类/作者/发布者）
func (q *AppQueryRequest) MatchesKeyword(m *App) bool {
	keyword := strings.ToLower(strings.TrimSpace(q.Keyword))
	if strings.Compare(keyword, ``) == 0 {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		m.Ident, m.Name, m.Summary, m.Tags, m.Category, m.Author, m.Publisher,
	}, ` `))
	return strings.Contains(haystack, keyword)
}

// MatchesType 判断应用是否命中类型筛选（docker / binary；未筛选恒为 true）。
// 按落库列匹配：同步时 specToModel 已把解析后的 Type 写入 App.Type。
func (q *AppQueryRequest) MatchesType(m *App) bool {
	if q.Type == nil || strings.Compare(strings.TrimSpace(*q.Type), ``) == 0 {
		return true
	}
	return strings.EqualFold(m.Type, strings.TrimSpace(*q.Type))
}

// 已安装应用的排序方式（sort 查询参数取值；空串 = 安装时间倒序，保持历史默认）
const (
	StoreInstalledSortName      = `name`      // 按应用名升序
	StoreInstalledSortInstalled = `installed` // 按安装时间倒序（与默认一致）
	StoreInstalledSortUpgraded  = `upgraded`  // 可升级的排在最前，同组内安装时间倒序
)

// InstalledQueryRequest 已安装应用查询参数
//
// 筛选字段全部是「空即不过滤」的可选语义：可落库的（分类 / 类型 / 作者 / 关键字）
// 在仓储层下发 SQL，需要实时探测的（运行状态 / 可升级）在服务层按探测结果精筛。
type InstalledQueryRequest struct {
	ID      *uint   `json:"id" form:"id"`             // ID
	Ident   *string `json:"ident" form:"ident"`       // 标识
	RepoKey *string `json:"repo_key" form:"repo_key"` // 仓库键

	Keyword    string  `json:"keyword" form:"keyword"`       // 关键字（名称 / 标识 / 简介 / 作者 / 分类模糊匹配）
	Category   *string `json:"cate" form:"cate"`             // 分类（来自应用描述，精确匹配）
	Type       *string `json:"type" form:"type"`             // 安装类型：docker / binary
	Author     *string `json:"author" form:"author"`         // 作者 / 团队名（精确匹配）
	RunState   *string `json:"run_state" form:"run_state"`   // 运行状态：running / stopped / failed / missing / unknown
	Upgradable *bool   `json:"upgradable" form:"upgradable"` // 仅返回可升级的应用（nil=不过滤）

	Sort string `json:"sort" form:"sort"` // 排序方式：空=安装时间倒序；name / installed / upgraded

	Page int `json:"page" form:"page"` // 页
	Size int `json:"size" form:"size"` // 大小
}

// Normalize 规范化分页与筛选参数（筛选值去空白，空白视为不过滤）
func (q *InstalledQueryRequest) Normalize() {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.Size <= 0 {
		q.Size = 20
	}
	q.Keyword = strings.TrimSpace(q.Keyword)
	q.Sort = strings.ToLower(strings.TrimSpace(q.Sort))
	q.Category = trimOptional(q.Category)
	q.Type = trimOptional(q.Type)
	q.Author = trimOptional(q.Author)
	q.RunState = trimOptional(q.RunState)
}

// trimOptional 去空白，空白值归一为 nil（nil 即不过滤，避免 `col = ”` 空筛选）
func trimOptional(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if strings.Compare(trimmed, ``) == 0 {
		return nil
	}
	return &trimmed
}

// InstalledViewParams 构造已安装应用视图的参数（测试与回填共用，避免长参数列表）
type InstalledViewParams struct {
	ID          uint   // 安装记录 ID
	Name        string // 应用标识，同时作为显示名
	InstalledAt uint   // 安装时间（用于排序）
	Upgradable  bool   // 是否有可升级版本
	RunState    string // 运行状态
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
	CleanupDatabases bool // 级联删除安装时创建的关联数据库与专属账号（Redis 关联不建库，无需删除）
}

// StoreArtifactUpgradeParams runner-go 产物升级参数（避免长参数列表）。
type StoreArtifactUpgradeParams struct {
	Ident        string
	Operator     string
	Version      string
	ArtifactURL  string
	ArtifactName string
	SHA256       string
}

// StoreUpdateFailureParams 应用更新失败记录参数。
type StoreUpdateFailureParams struct {
	Installed   *Installed
	Type        string
	FromVersion string
	ToVersion   string
	Trigger     string
	Operator    string
	Message     string
}

// StoreUpdateStartParams 应用更新开始记录参数。
type StoreUpdateStartParams struct {
	Installed   *Installed
	Type        string
	FromVersion string
	ToVersion   string
	Trigger     string
	Operator    string
	TaskID      string
}
