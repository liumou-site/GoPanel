// model.go 应用商店域的落库实体与领域方法。
//
// 仓库源（Repo）→ 应用（App）→ 已安装记录（Installed）三层：
// 仓库源支持 http(s) 远端地址与本地目录，共用同一套 TOML 规范；
// App.Spec 保存规范化后的 TOML 描述原文。
package store

import (
	"fmt"
	"net/url"
	"strings"
)

// Repo 应用商店仓库源（用户只需填写仓库地址即可拉取商店内容）。
// 同时支持 http(s):// 远端地址与本地目录路径，二者共用同一套 TOML 规范。
type Repo struct {
	Id            uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                      // 主键ID
	Key           string `gorm:"column:key;size:120;index" json:"key" xml:"key"`                               // 唯一 KEY：应用登记与安装目录用它（而非 URL），创建时确定后不可改
	Name          string `gorm:"column:name;size:100" json:"name" xml:"name"`                                  // 名称
	URL           string `gorm:"column:url;size:500" json:"url" xml:"url"`                                     // 仓库地址：远端索引地址或本地目录
	Branch        string `gorm:"column:branch;size:100" json:"branch" xml:"branch"`                            // 远端仓库分支（缺省 main）
	Description   string `gorm:"column:description;size:255" json:"description" xml:"description"`             // 描述
	Enabled       string `gorm:"column:enabled;size:10" json:"enabled" xml:"enabled"`                          // 1=启用 0=停用
	Official      string `gorm:"column:official;size:10" json:"official" xml:"official"`                       // 1=中心商店（内置预置；官方应用据此走默认自定义网络，见 store_repo_official.go）
	Priority      int    `gorm:"column:priority" json:"priority" xml:"priority"`                               // 排序，越小越靠前
	AppCount      uint   `gorm:"column:app_count;default:0" json:"app_count" xml:"app_count"`                  // 最近同步的应用数量
	LastSyncAt    uint   `gorm:"column:last_sync_at" json:"last_sync_at" xml:"last_sync_at"`                   // 最近同步时间（Unix 秒）
	LastSyncError string `gorm:"column:last_sync_error;size:500" json:"last_sync_error" xml:"last_sync_error"` // 同步错误
	Created       uint   `gorm:"column:created" json:"-" xml:"-"`                                              // 创建时间（不对外输出）
	Updated       uint   `gorm:"column:updated" json:"-" xml:"-"`                                              // 修改时间（不对外输出）
}

// TableName 表名
func (Repo) TableName() string { return `store_repo` }

// ApplyDefaults 新建仓库源时的默认值规范化
func (m *Repo) ApplyDefaults() {
	m.URL = strings.TrimSpace(m.URL)
	if m.Name == `` {
		m.Name = m.URL
	}
	if m.Enabled == `` {
		m.Enabled = `1`
	}
	if m.Branch == `` {
		m.Branch = `main`
	}
}

// IsRemote 判断仓库源是否为远端地址（否则视为本地目录）
func (m *Repo) IsRemote() bool {
	lower := strings.ToLower(m.URL)
	return strings.HasPrefix(lower, `http://`) || strings.HasPrefix(lower, `https://`)
}

// StreamKey 生成仓库源的流媒体键（启用状态 + 优先级），供分页查询定位
func (m *Repo) StreamKey() string {
	return fmt.Sprintf(`%s:%06d`, m.Enabled, m.Priority)
}

// IndexURL 计算远端仓库源的索引文件地址。
// 允许用户填写仓库根地址（自动补 /index.toml）或直接填写 toml 文件地址。
func (m *Repo) IndexURL() string {
	raw := strings.TrimSpace(m.IndexURLRaw())
	if raw == `` {
		return ``
	}
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if strings.HasSuffix(strings.ToLower(u.Path), `.toml`) {
		return u.String()
	}
	u.Path = strings.TrimSuffix(u.Path, `/`) + `/index.toml`
	return u.String()
}

// IndexURLRaw 返回未加工索引地址：远端仓库按分支拼装，本地目录按原始值
func (m *Repo) IndexURLRaw() string {
	if !m.IsRemote() {
		return strings.TrimRight(strings.TrimSpace(m.URL), `/`)
	}
	return strings.TrimRight(strings.TrimSpace(m.URL), `/`)
}

// App 商店应用（由仓库源同步而来，Spec 保存规范化后的 TOML 描述原文）
type App struct {
	Id           uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                                           // 主键ID
	RepoKey      string `gorm:"column:repo_key;size:300;uniqueIndex:uk_repo_ident" json:"repo_key" xml:"repo_key"` // 仓库源主键
	Ident        string `gorm:"column:ident;size:120;uniqueIndex:uk_repo_ident" json:"ident" xml:"ident"`          // 应用唯一标识
	Name         string `gorm:"column:name;size:120" json:"name" xml:"name"`                                       // 名称
	Version      string `gorm:"column:version;size:50" json:"version" xml:"version"`                               // 版本（应用描述声明的注册版本）
	ImageTag     string `gorm:"column:image_tag;size:50" json:"image_tag" xml:"image_tag"`                         // 同步时查到的实际版本 tag（CNB 制品库镜像 tag / 项目平台 Git tag；查询失败为空，展示回退 version）
	Category     string `gorm:"column:category;size:50" json:"category" xml:"category"`                            // 分类
	Type         string `gorm:"column:type;size:20" json:"type" xml:"type"`                                        // 应用类型：docker（容器编排，缺省）/ binary（二进制 + systemd）
	Icon         string `gorm:"column:icon;size:500" json:"icon" xml:"icon"`                                       // 图标
	Website      string `gorm:"column:website;size:500" json:"website" xml:"website"`                              // 官网（官方产品站；未声明为空）
	Homepage     string `gorm:"column:homepage;size:500" json:"homepage" xml:"homepage"`                           // 主页（项目页 / 文档站）
	Repository   string `gorm:"column:repository;size:500" json:"repository" xml:"repository"`                     // 仓库
	OpenSource   string `gorm:"column:open_source;size:3" json:"open_source" xml:"open_source"`                    // 是否开源应用（on/off；on 时 repository 必填，面板据此自动拉取版本 tag）
	License      string `gorm:"column:license;size:50" json:"license" xml:"license"`                               // 协议
	Author       string `gorm:"column:author;size:120" json:"author" xml:"author"`                                 // 作者
	AuthorURL    string `gorm:"column:author_url;size:500" json:"author_url" xml:"author_url"`                     // 作者 / 团队主页（可选，卡片上可点击）
	Publisher    string `gorm:"column:publisher;size:120" json:"publisher" xml:"publisher"`                        // 发布者（应用发布主体名称，app.toml 的 [publisher] 声明，可选）
	PublisherURL string `gorm:"column:publisher_url;size:500" json:"publisher_url" xml:"publisher_url"`            // 发布者主页（可选，卡片上可点击）
	Summary      string `gorm:"column:summary;size:500" json:"summary" xml:"summary"`                              // 简介
	Description  string `gorm:"column:description;type:text" json:"description" xml:"description"`                 // 描述
	Tags         string `gorm:"column:tags;size:255" json:"tags" xml:"tags"`                                       // 逗号分隔
	Requires     string `gorm:"column:requires;size:255" json:"requires" xml:"requires"`                           // 逗号分隔
	Channel      string `gorm:"column:channel;size:20" json:"channel" xml:"channel"`                               // 缺省版本类型（stable / beta / dev）
	Channels     string `gorm:"column:channels;size:120" json:"channels" xml:"channels"`                           // 逗号包围的可用版本类型（,stable,beta,）
	UpdatedAt    uint   `gorm:"column:updated_at" json:"updated_at" xml:"updated_at"`                              // 应用最后更新时间（Unix 秒）
	Arch         string `gorm:"column:arch;size:120" json:"arch" xml:"arch"`                                       // 逗号包围的支持架构（,amd64,arm64,；空=不限）
	Spec         string `gorm:"column:spec;type:text" json:"-" xml:"-"`                                            // 应用描述 TOML 原文（不对外输出）
	File         string `gorm:"column:file;size:300" json:"-" xml:"-"`                                             // 相对仓库根的文件路径（不对外输出）
	LastAppURL   string `gorm:"column:last_app_url;size:500" json:"-" xml:"-"`                                     // 同步时该应用描述文件的实际地址（自注册方式为绝对地址；不对外输出）
	SyncedAt     uint   `gorm:"column:synced_at" json:"-" xml:"-"`                                                 // 同步时间（不对外输出）
	Created      uint   `gorm:"column:created" json:"-" xml:"-"`                                                   // 创建时间（不对外输出）
	Updated      uint   `gorm:"column:updated" json:"-" xml:"-"`                                                   // 修改时间（不对外输出）
}

// TableName 表名
func (App) TableName() string { return `store_app` }

// Installed 已安装应用（记录渲染结果与安装日志）
type Installed struct {
	Id          uint   `gorm:"primaryKey;column:id" json:"id" xml:"id"`                             // 主键ID
	Ident       string `gorm:"column:ident;size:120;uniqueIndex" json:"ident" xml:"ident"`          // 标识
	AppName     string `gorm:"column:app_name;size:120" json:"app_name" xml:"app_name"`             // 应用名
	Version     string `gorm:"column:version;size:50" json:"version" xml:"version"`                 // 版本
	Type        string `gorm:"column:type;size:20" json:"type" xml:"type"`                          // 安装类型：docker / binary（多类型应用安装时固化所选类型，空=兼容旧记录）
	RepoKey     string `gorm:"column:repo_key;size:300" json:"repo_key" xml:"repo_key"`             // 仓库键
	WorkDir     string `gorm:"column:work_dir;size:500" json:"work_dir" xml:"work_dir"`             // 工作目录
	EnvFile     string `gorm:"column:env_file;size:500" json:"env_file" xml:"env_file"`             // 环境文件
	Vars        string `gorm:"column:vars;type:text" json:"vars" xml:"vars"`                        // 换行分隔的 KEY=VALUE
	Status      string `gorm:"column:status;size:20" json:"status" xml:"status"`                    // installed / installed:edited / failed（卸载成功即删除记录）
	Logs        string `gorm:"column:logs;type:text" json:"logs" xml:"logs"`                        // 日志
	InstalledBy string `gorm:"column:installed_by;size:100" json:"installed_by" xml:"installed_by"` // 安装者
	InstalledAt uint   `gorm:"column:installed_at" json:"installed_at" xml:"installed_at"`          // 安装时间
	// AI 平台账户绑定（安装时记录，供删除引用校验与详情展示；切换绑定时重写 .env）
	AIAccountUuid string `gorm:"column:ai_account_uuid;size:36;index" json:"ai_account_uuid" xml:"ai_account_uuid"`
	// Databases 安装时创建的数据库关联清单（JSON，见 InstalledDBLink；
	// 卸载时展示并支持勾选同步删除）
	Databases string `gorm:"column:databases;type:text" json:"databases" xml:"databases"`
	AIModel   string `gorm:"column:ai_model;size:100" json:"ai_model" xml:"ai_model"`
	// 以下三列是安装时从应用描述固化的副本：列表筛选（分类 / 作者）与关键字搜索
	// 要在 SQL 里完成，否则只能全表取回内存筛，分页会失真
	Category string `gorm:"column:category;size:100;index" json:"category" xml:"category"` // 分类（来自应用描述）
	Summary  string `gorm:"column:summary;size:500" json:"summary" xml:"summary"`          // 简介（来自应用描述）
	Author   string `gorm:"column:author;size:120;index" json:"author" xml:"author"`       // 作者 / 团队名（来自应用描述）
	Created  uint   `gorm:"column:created" json:"-" xml:"-"`                               // 创建时间（不对外输出）
	Updated  uint   `gorm:"column:updated" json:"-" xml:"-"`                               // 修改时间（不对外输出）
}

// TableName 表名
func (Installed) TableName() string { return `store_installed` }
