// Responses.go 应用商店域的读操作响应体（出参）。
package store

// RepoCreateResult 新增应用商店仓库响应。
type RepoCreateResult struct {
	ID uint `json:"id"` // ID
}

// RepoView 仓库源视图（不含落库实体的内部时间戳）。
// Official 为 1 表示中心商店：其应用在同步时会被补写默认自定义网络
// （见 service/store/store_network_official.go），前端与网关据此判断。
type RepoView struct {
	Id            uint   `json:"id"`              // 主键ID
	Key           string `json:"key"`             // 唯一 KEY（应用登记与安装目录使用）
	Name          string `json:"name"`            // 名称
	URL           string `json:"url"`             // 仓库地址
	Branch        string `json:"branch"`          // 远端分支
	Description   string `json:"description"`     // 描述
	Enabled       string `json:"enabled"`         // 1=启用 0=停用
	Official      string `json:"official"`        // 1=中心商店
	Priority      int    `json:"priority"`        // 排序
	AppCount      uint   `json:"app_count"`       // 当前应用数量（列表实时统计，统计失败回退同步快照）
	LastSyncAt    uint   `json:"last_sync_at"`    // 最近同步时间
	LastSyncError string `json:"last_sync_error"` // 同步错误
}

// NewRepoView 由实体构建仓库源视图。
func NewRepoView(m *Repo) *RepoView {
	if m == nil {
		return nil
	}
	return &RepoView{
		Id: m.Id, Key: m.Key, Name: m.Name, URL: m.URL, Branch: m.Branch, Description: m.Description,
		Enabled: m.Enabled, Official: m.Official, Priority: m.Priority,
		AppCount: m.AppCount, LastSyncAt: m.LastSyncAt, LastSyncError: m.LastSyncError,
	}
}

// NewRepoViews 批量构建仓库源视图。
func NewRepoViews(rows []*Repo) []*RepoView {
	views := make([]*RepoView, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewRepoView(row))
	}
	return views
}

// PortView 已发布宿主端口视图：端口号 + 访问类型。
// Type 自应用描述 [[ports]] 按容器端口匹配取得：http / https（Web 端口，
// 前端拼接跳转 URL）/ tcp / udp（数据库、DNS 等非 Web 端口，不拼接），
// 未匹配缺省 tcp。
type PortView struct {
	Port int    `json:"port"` // 已发布的宿主端口
	Type string `json:"type"` // 访问类型：http / https / tcp / udp
}

// InstalledView 已安装应用记录视图。
type InstalledView struct {
	Id            uint   `json:"id"`              // 主键ID
	AppName       string `json:"app_name"`        // 应用名
	Ident         string `json:"ident"`           // 应用标识
	RepoKey       string `json:"repo_key"`        // 所属仓库键
	Version       string `json:"version"`         // 版本（安装记录值；实际运行版本见 current_version）
	WorkDir       string `json:"work_dir"`        // 工作目录（相对面板工作目录）
	WorkDirAbs    string `json:"work_dir_abs"`    // 工作目录绝对路径（service 层换算）
	EnvFile       string `json:"env_file"`        // 变量文件
	Vars          string `json:"vars"`            // 变量（KEY=VALUE 换行分隔）
	Status        string `json:"status"`          // 安装状态
	Logs          string `json:"logs"`            // 安装日志
	InstalledBy   string `json:"installed_by"`    // 执行人
	InstalledAt   uint   `json:"installed_at"`    // 安装时间
	AIAccountUuid string `json:"ai_account_uuid"` // 绑定的 AI 平台账户 UUID（空=未绑定）
	AIModel       string `json:"ai_model"`        // 安装时使用的模型
	// 以下为列表展示的补充信息（由 service 层组装，不在安装记录表内）
	Icon           string `json:"icon"`          // 应用图标（来自应用描述，认不出为空）
	Category       string `json:"category"`      // 分类（来自应用描述）
	Type           string `json:"type"`          // 应用类型：docker / binary（安装记录优先，空时取应用描述）
	Engine         string `json:"engine"`        // 容器所属引擎（docker / kiri / podman / nerdctl；仅容器引用解析到时返回）
	EngineOwner    string `json:"engine_owner"`  // 容器引擎所属宿主用户（rootless 引擎）
	EngineEndpoint string `json:"-"`             // 容器引擎端点（内部路由用，不对外返回）
	Summary        string `json:"summary"`       // 简介（来自应用描述）
	Author         string `json:"author"`        // 作者 / 团队名（来自应用描述，认不出为空）
	AuthorURL      string `json:"author_url"`    // 作者 / 团队主页（来自应用描述）
	Publisher      string `json:"publisher"`     // 发布者（来自应用描述，未声明为空）
	PublisherURL   string `json:"publisher_url"` // 发布者主页（来自应用描述）
	// Website / Homepage 应用对外地址（来自应用描述，未声明为空）。
	// 「访问官网」按 website → homepage → repository 依次回退：
	// website 是官方产品站，homepage 多用于项目页 / 文档站
	Website  string `json:"website"`
	Homepage string `json:"homepage"`
	// Repository 源码 / 项目仓库地址（来自应用描述）：应用没写官网时按钮退到项目主页
	Repository string `json:"repository"`
	// CurrentVersion / CurrentVersionSource 当前实际版本与来源：
	// 二进制应用声明 [binary] version_arg 时探测实际运行版本（source=probe），
	// 探测失败或未声明时回退安装记录版本（source=record）。不回写数据库。
	CurrentVersion       string `json:"current_version"`
	CurrentVersionSource string `json:"current_version_source"`
	// 目标版本信息（不可升级时全部为空，前端不占位）。
	// Docker 应用不再按 tag 比版本，UpdateMode=image 时没有 TargetTag，
	// 改由 ImageRef / 摘要说明「镜像有更新」；二进制应用 UpdateMode=tag。
	UpdateMode         string     `json:"update_mode"`          // 更新判定方式：image（Docker 镜像）/ tag（二进制版本）
	ImageRef           string     `json:"image_ref"`            // 有更新的镜像引用（仅 Docker）
	CurrentImageDigest string     `json:"current_image_digest"` // 本地镜像摘要（仅 Docker）
	TargetImageDigest  string     `json:"target_image_digest"`  // 远端镜像摘要（仅 Docker）
	TargetTag          string     `json:"target_tag"`           // 目标 tag 原文（如 v0.4.2 / 0.1.18，以平台为准）
	LatestVersion      string     `json:"latest_version"`       // 平台最新版本 tag 原文，供「已是最新」展示
	IsLatest           bool       `json:"is_latest"`            // 当前已是平台最新版本
	TargetChannel      string     `json:"target_channel"`       // 目标发布通道：stable / prerelease / dev
	TargetChannelLabel string     `json:"target_channel_label"` // 通道展示名：正式版 / 预发布 / 开发版
	TargetPrerelease   bool       `json:"target_prerelease"`    // 平台是否标记该版本为预发布
	TargetPublishedAt  int64      `json:"target_published_at"`  // 该 tag 的发布时间（Unix 秒，0=未知）
	Upgradable         bool       `json:"upgradable"`           // 是否有可用更新：Docker 看镜像摘要，二进制看版本 tag（探测优先）
	RunState           string     `json:"run_state"`            // 运行状态：running / stopped / failed / missing / unknown（docker 含 starting / unhealthy）
	Ports              []PortView `json:"ports"`                // 已发布宿主端口（升序去重，含访问类型）
	// ProxyURLs 反向代理访问地址（应用端口自动创建的上游被站点绑定时给出，
	// SSL 启用为 https；与端口直连访问方式并存）
	ProxyURLs []string `json:"proxy_urls"`
	// InstallTaskId 安装中的后台任务 ID（仅 status=installing 且任务仍在运行时返回，
	// 供已安装卡片点击「安装中」重新打开安装进度弹窗）
	InstallTaskId string `json:"install_task_id"`
}

// NewInstalledView 由实体构建已安装记录视图。
func NewInstalledView(m *Installed) *InstalledView {
	if m == nil {
		return nil
	}
	return &InstalledView{
		Id: m.Id, AppName: m.AppName, Ident: m.Ident, RepoKey: m.RepoKey,
		Version: m.Version, WorkDir: m.WorkDir, EnvFile: m.EnvFile, Vars: m.Vars,
		Status: m.Status, Logs: m.Logs, InstalledBy: m.InstalledBy, InstalledAt: m.InstalledAt,
		AIAccountUuid: m.AIAccountUuid, AIModel: m.AIModel,
		// 安装时固化的部署类型优先（多类型应用按实际安装形态展示 / 探测版本）；
		// 旧记录为空，由 service 层用应用描述回填
		Type:     m.Type,
		RunState: `unknown`,
	}
}

// NewInstalledViews 批量构建已安装记录视图。
func NewInstalledViews(rows []*Installed) []*InstalledView {
	views := make([]*InstalledView, 0, len(rows))
	for _, row := range rows {
		views = append(views, NewInstalledView(row))
	}
	return views
}
