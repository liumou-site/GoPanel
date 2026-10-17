package service

import (
	"fmt"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// StoreSpecSchema 当前支持的商店应用描述规范版本
const StoreSpecSchema = `gopanel.store/v1`

// 应用类型：docker=容器编排（缺省）/ binary=二进制 + systemd 管理
const (
	StoreTypeDocker = `docker`
	StoreTypeBinary = `binary`
)

// StoreAppSpec 商店应用描述（TOML）—— 规范化后的字段。
// 应用作者只需提供一份 app.toml，安装参数由 Options 声明，
// 前端据此自动渲染表单，无需为每个应用单独适配。
type StoreAppSpec struct {
	Schema       string             // 描述规范版本
	Ident        string             // 应用标识（唯一）
	Name         string             // 应用展示名
	Version      string             // 应用版本
	Category     string             // 应用分类
	Type         string             // 主应用类型：docker / binary（Types[0]，保持旧字段语义）
	Types        []string           // 支持的全部应用类型（docker / binary；可同时声明两种）
	Icon         string             // 应用图标 URL
	Homepage     string             // 应用主页
	Repository   string             // 源码仓库地址
	OpenSource   bool               // 是否开源应用（true 时 Repository 必填且须为 GitHub/Gitee/CNB 地址，面板据此自动拉取版本 tag）
	License      string             // 开源协议
	Author       string             // 作者 / 团队名
	AuthorURL    string             // 作者主页
	Publisher    string             // 发布者（应用发布主体名称，可选；无缺省回退）
	PublisherURL string             // 发布者主页（可选）
	Summary      string             // 一句话简介
	Description  string             // 详细描述
	Tags         []string           // 标签列表
	Updated      string             // 描述中声明的最后更新日期（可读文本，如 2026-09-23）
	UpdatedAt    uint               // 已解析的最后更新时间（Unix 秒；0 表示描述未声明或不可解析）
	Compose      string             // docker-compose 模板内容
	Binary       *StoreBinary       // 二进制应用描述（type = binary 时必填）
	Options      []StoreOption      // 安装参数定义
	Volumes      []StoreMount       // 卷挂载声明
	Ports        []StorePort        // 端口暴露建议
	HealthChecks []StoreHealthCheck // 健康检查声明（按服务；空表示由编排自带为准）
	Networks     []StoreNetwork     // 自定义网络声明（安装时注入编排顶层 networks）
	Requires     []string           // 依赖项
	Channels     []StoreChannel     // 版本渠道列表
	Arch         []string           // 支持的 CPU 架构
	Databases    []*StoreDatabase   // 数据库关联声明（按组；空表示无需数据库）
	Permissions  StorePermissions   // 应用声明的特殊权限（安装时展示风险提示并要求确认）
	Raw          []byte             // 原始 TOML 内容
}

// StoreBinary 二进制应用描述（type = binary 时必填）。
// 安装流程：下载 URL 指向的 .tar.gz 归档 → 解压到应用工作目录 → 按
// BinaryPath 定位可执行文件（chmod +x）→ Symlink 为 true 时软链接到
// /usr/local/bin → 把 Unit 写入 /etc/systemd/system/gopanel-<ident>.service
// → daemon-reload → enable/start，服务由 systemd 管理。
type StoreBinary struct {
	URL        string `json:"url"`         // 下载地址（仅支持 .tar.gz 归档）
	BinaryPath string `json:"binary_path"` // 解压后可执行文件的相对路径（相对解压根，禁止 ../ 越界）
	Symlink    bool   `json:"symlink"`     // 是否软链接到 /usr/local/bin
	Unit       string `json:"unit"`        // systemd 单元配置（[Unit] / [Service] 段）
}

// StoreDatabase 应用声明安装时可关联的数据库。
// required=true 时安装表单强制从「数据库管理」选择匹配类型的已有实例；
// required=false（缺省）时表单出现「使用外部数据库」勾选，勾选后才关联。
// 关联后面板在该实例上自动创建数据库与账号（账号/密码默认随机），并把连接
// 信息按绑定的变量名（Env，未绑定的槽位用 DB_* 默认名）注入 compose 与 .env。
type StoreDatabase struct {
	Types    []string         `json:"types"`    // 可关联的实例类型（mysql / mariadb，视为同组兼容）
	Name     string           `json:"name"`     // 默认数据库名（空串表示取应用 ident）
	User     string           `json:"user"`     // 默认数据库用户名（空串表示安装时随机生成）
	Required bool             `json:"required"` // 是否必须关联（false=可选，安装时勾选使用外部数据库才关联）
	Env      StoreDatabaseEnv `json:"env"`      // 连接信息绑定的变量名（空槽位回退 DB_* 默认名）
}

// StoreDatabaseEnv 连接信息绑定的变量名：应用镜像读取数据库配置的
// 环境变量名各不相同（如 IPAM_GO_DB_NAM），由应用声明、面板负责赋值。
type StoreDatabaseEnv struct {
	Host     string `json:"host"`     // 数据库地址绑定的变量名（空=DB_HOST）
	Port     string `json:"port"`     // 端口绑定的变量名（空=DB_PORT）
	Name     string `json:"name"`     // 数据库名绑定的变量名（空=DB_NAME）
	User     string `json:"user"`     // 用户名绑定的变量名（空=DB_USER）
	Password string `json:"password"` // 密码绑定的变量名（空=DB_PASSWORD）
}

// StoreChannel 版本类型（渠道）定义：一个应用可声明多个渠道，安装时由用户选择。
// 渠道取值固定三档：stable（稳定版）/ beta（测试版）/ dev（开发版）。
type StoreChannel struct {
	Name        string `json:"name"`        // 渠道名（stable / beta / dev）
	Label       string `json:"label"`       // 展示名（缺省取内置中文名）
	Image       string `json:"image"`       // 该渠道对应的镜像（可引用 ${VAR} 安装参数）
	Description string `json:"description"` // 渠道说明
	Default     bool   `json:"default"`     // 是否缺省渠道（有且仅有一个）
}

// StoreOption 安装参数定义（前端据此自动生成表单控件）。
// 字段的 json 标签与前端 src/api/store.ts 的 StoreOption 一一对应。
type StoreOption struct {
	Name        string              `json:"name"`         // 变量名（展示用）
	Key         string              `json:"key"`          // 提交键名
	Label       string              `json:"label"`        // 表单标签
	Type        string              `json:"type"`         // 控件类型
	Default     string              `json:"default"`      // 默认值
	Required    bool                `json:"required"`     // 是否必填
	Recommended string              `json:"recommended"`  // 推荐值
	Placeholder string              `json:"placeholder"`  // 占位提示
	Description string              `json:"description"`  // 字段说明
	Group       string              `json:"group"`        // 参数分组
	Advanced    bool                `json:"advanced"`     // 是否高级参数
	Pattern     string              `json:"pattern"`      // 校验正则
	Min         *float64            `json:"min"`          // 数值下限
	Max         *float64            `json:"max"`          // 数值上限
	Options     []StoreOptionChoice `json:"options"`      // 枚举候选项
	VisibleWhen string              `json:"visible_when"` // 可见性依赖
}

// StoreOptionChoice 枚举型参数的候选项
type StoreOptionChoice struct {
	Value string `json:"value"` // 选项值
	Label string `json:"label"` // 展示名
}

// StoreMount 卷挂载声明。
// UID / GID 用字符串承载：既可以是数字 ID（如 "10001"），也可以是英文用户名 / 组名
// （如 "www-data"）。声明后安装前会把宿主机目录（递归）属主调整为 uid:gid，
// 供镜像内以非 root 用户运行的进程读写；两者都为空表示不处理。
type StoreMount struct {
	Host      string `json:"host"`      // 宿主机路径
	Container string `json:"container"` // 容器内路径
	ReadOnly  bool   `json:"read_only"` // 是否只读
	UID       string `json:"uid"`       // 目标属主：数字 uid 或英文用户名（空=不调整属主）
	GID       string `json:"gid"`       // 目标属组：数字 gid 或英文组名（空=缺省取 uid）
	// SyncFrom 配置初始化：宿主机路径不存在时从容器内该路径补齐（空=不同步）；
	// 已存在的宿主机内容一律保留，见 store_sync.go。
	SyncFrom string `json:"sync_from"`
	// SyncRequired 同步失败是否中断安装（缺省 false：仅告警，容器仍按现有配置启动）
	SyncRequired bool `json:"sync_required"`
}

// StorePort 建议的端口暴露。
// Type 为访问类型：http / https（Web 端口，已安装列表据此拼接跳转 URL）/
// tcp / udp（数据库、DNS 等非 Web 端口，不拼接跳转 URL）；缺省 tcp，
// 协议为 udp 且未声明类型时按 udp 处理。
type StorePort struct {
	Host      string `json:"host"`      // 宿主机端口
	Container string `json:"container"` // 容器内端口
	Protocol  string `json:"protocol"`  // 协议（tcp / udp）
	Type      string `json:"type"`      // 访问类型：http / https / tcp / udp
}

// StoreHealthCheck 单个服务的健康检查声明。安装时注入编排文件对应服务的
// healthcheck 段（服务已自带 healthcheck 时跳过并告警）；compose 运行状态
// 探测会读取容器 Health，配合模板内 depends_on 的 service_healthy 条件即可
// 实现「前端等后端健康后再启动」的多容器依赖编排。
type StoreHealthCheck struct {
	Service     string `json:"service"`      // 服务名（compose services 键）
	Type        string `json:"type"`         // http / cmd
	Port        string `json:"port"`         // http：容器内探测端口（支持 ${VAR} 安装参数）
	Path        string `json:"path"`         // http：探测路径（空 = /health）
	Host        string `json:"host"`         // http：探测地址（空 = 127.0.0.1）
	Command     string `json:"command"`      // cmd：完整探测命令（在容器内执行）
	Interval    int    `json:"interval"`     // 检查间隔秒（0 = 缺省 30）
	Timeout     int    `json:"timeout"`      // 单次超时秒（0 = 缺省 10）
	Retries     int    `json:"retries"`      // 判定不健康所需失败次数（0 = 缺省 3）
	StartPeriod int    `json:"start_period"` // 启动宽限期秒（0 = 不设宽限）
}

// FileSchemaName 返回应用描述文件名的规范称谓
func FileSchemaName() string { return `app.toml` }

// HasType 报告应用是否支持指定部署类型（docker / binary）。
func (s *StoreAppSpec) HasType(typ string) bool {
	for _, t := range s.Types {
		if t == typ {
			return true
		}
	}
	return false
}

// resolveStoreInstallType 解析本次安装的部署类型：requested 为空取应用主类型
// （兼容既有无类型参数的调用）；非空必须落在应用声明的类型范围内，否则报错。
func resolveStoreInstallType(spec *StoreAppSpec, requested string) (string, error) {
	if strings.TrimSpace(requested) == `` {
		return spec.Type, nil
	}
	if !spec.HasType(requested) {
		return ``, fmt.Errorf(`应用 %s 不支持安装类型 %q（支持：%s）`, spec.Ident, requested, strings.Join(spec.Types, ` / `))
	}
	return requested, nil
}

// ParseStoreApp 解析并规范化应用描述 TOML
func ParseStoreApp(data []byte) (*StoreAppSpec, error) {
	raw := &appFileRaw{}
	if err := toml.Unmarshal(data, raw); err != nil {
		return nil, fmt.Errorf(`解析应用描述失败: %w`, err)
	}
	volumes, err := normalizeMounts(raw.Volumes)
	if err != nil {
		return nil, err
	}
	types, err := normalizeStoreTypes(raw.Type)
	if err != nil {
		return nil, err
	}
	spec := &StoreAppSpec{
		Schema:       strings.TrimSpace(raw.Schema),
		Ident:        strings.TrimSpace(raw.Ident),
		Name:         strings.TrimSpace(raw.Name),
		Version:      strings.TrimSpace(raw.Version),
		Category:     normalizeStoreCategory(raw.Category),
		Type:         types[0],
		Types:        types,
		Icon:         strings.TrimSpace(raw.Icon),
		Homepage:     strings.TrimSpace(raw.Homepage),
		Repository:   strings.TrimSpace(raw.Repository),
		OpenSource:   raw.OpenSource,
		License:      strings.TrimSpace(raw.License),
		Author:       strings.TrimSpace(raw.Author),
		AuthorURL:    strings.TrimSpace(raw.AuthorURL),
		Publisher:    strings.TrimSpace(raw.Publisher),
		PublisherURL: strings.TrimSpace(raw.PublisherURL),
		Summary:      strings.TrimSpace(raw.Summary),
		Description:  strings.TrimSpace(raw.Description),
		Tags:         raw.Tags,
		Updated:      strings.TrimSpace(raw.Updated),
		Compose:      strings.TrimSpace(raw.Compose),
		Volumes:      volumes,
		Ports:        normalizePorts(raw.Ports),
		HealthChecks: normalizeStoreHealthChecks(raw.HealthChecks),
		Requires:     raw.Requires,
		Raw:          data,
	}
	// 类型与描述段的一致性：声明了 binary 就必须有 [binary] 段（否则安装无从
	// 下载）；[binary] 段存在但没声明 binary 类型同样报错（作者写错一半）。
	// compose 模板与 binary 段允许共存 —— 同一个应用可同时发布两种部署形态。
	if spec.HasType(StoreTypeBinary) {
		binary, err := normalizeStoreBinary(raw.Binary)
		if err != nil {
			return nil, err
		}
		spec.Binary = binary
	} else if raw.Binary != nil {
		return nil, fmt.Errorf(`应用声明了 [binary] 段但 type 不含 binary，请在 app.toml 顶层声明 type = "binary" 或 type = ["docker", "binary"]`)
	}
	if spec.Compose != `` && !spec.HasType(StoreTypeDocker) {
		return nil, fmt.Errorf(`应用提供了 compose 模板但 type 不含 docker，请声明 type = "docker" 或 type = ["docker", "binary"]`)
	}
	networks, err := normalizeStoreNetworks(raw.Networks)
	if err != nil {
		return nil, err
	}
	spec.Networks = networks
	spec.Options = normalizeOptions(raw.Options)
	spec.Channels = normalizeStoreChannels(raw.Channels)
	spec.Arch = normalizeStoreArch(raw.Arch)
	db, err := normalizeStoreDatabases(raw, spec.Ident)
	if err != nil {
		return nil, err
	}
	spec.Databases = db
	if len(spec.Databases) > 0 {
		if err := rejectStoreDatabaseOptionConflict(spec.Options, spec.Databases); err != nil {
			return nil, err
		}
	}
	if spec.Schema == `` {
		spec.Schema = StoreSpecSchema
	}
	if spec.Name == `` {
		spec.Name = spec.Ident
	}
	if spec.Icon == `` && spec.Homepage != `` {
		spec.Icon = faviconFromURL(spec.Homepage)
	}
	spec.Permissions = normalizeStorePermissions(raw.Permissions)
	spec.UpdatedAt = parseStoreUpdated(spec.Updated)
	if spec.OpenSource {
		// 开源应用必须附上可识别的项目地址，否则面板无法自动获取版本 tag
		if _, err := parseStoreRepoTarget(spec.Repository); err != nil {
			return nil, fmt.Errorf(`开源应用（open_source = true）必须填写 repository 项目地址: %w`, err)
		}
	}
	return spec, nil
}
