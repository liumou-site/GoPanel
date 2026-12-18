// store_spec_raw.go app.toml 原始映射结构（仅用于解析，随后规范化为 StoreAppSpec）。
package service

// appFileRaw app.toml 的原始映射结构（仅用于解析，随后规范化为 StoreAppSpec）
type appFileRaw struct {
	Schema       string                       `toml:"schema"`        // 描述规范版本
	Ident        string                       `toml:"ident"`         // 应用标识
	Name         string                       `toml:"name"`          // 应用展示名
	Version      string                       `toml:"version"`       // 应用版本
	Category     string                       `toml:"category"`      // 应用分类
	Type         any                          `toml:"type"`          // 应用类型：docker（缺省）/ binary / package；可写字符串或数组同时发布多种部署形态
	Icon         string                       `toml:"icon"`          // 应用图标 URL
	Website      string                       `toml:"website"`       // 应用官网（官方产品站）
	Homepage     string                       `toml:"homepage"`      // 应用主页（项目页 / 文档站）
	Repository   string                       `toml:"repository"`    // 源码仓库地址
	OpenSource   bool                         `toml:"open_source"`   // 是否开源应用（true 时 repository 必填，面板据此自动拉取版本 tag）
	License      string                       `toml:"license"`       // 开源协议
	Author       string                       `toml:"author"`        // 作者 / 团队名
	AuthorURL    string                       `toml:"author_url"`    // 作者主页
	Publisher    string                       `toml:"publisher"`     // 发布者（应用发布主体名称，可选）
	PublisherURL string                       `toml:"publisher_url"` // 发布者主页（可选）
	Summary      string                       `toml:"summary"`       // 一句话简介
	Description  string                       `toml:"description"`   // 详细描述
	Tags         []string                     `toml:"tags"`          // 标签列表
	Updated      string                       `toml:"updated"`       // 最后更新日期文本
	Compose      string                       `toml:"compose"`       // docker-compose 模板
	Binary       *binaryRaw                   `toml:"binary"`        // 二进制应用描述（type = binary 时必填）
	Package      *packageRaw                  `toml:"package"`       // 原生包应用描述（type = package 时必填）
	Options      []optionRaw                  `toml:"options"`       // 安装参数
	Volumes      []mountRaw                   `toml:"volumes"`       // 卷挂载
	Ports        []portRaw                    `toml:"ports"`         // 端口暴露
	HealthChecks []healthCheckRaw             `toml:"healthchecks"`  // 健康检查声明（按服务）
	Networks     []networkRaw                 `toml:"networks"`      // 自定义网络声明
	Requires     []string                     `toml:"requires"`      // 依赖项
	Channels     []channelRaw                 `toml:"channels"`      // 版本渠道
	Dev          bool                         `toml:"dev"`           // 是否发布开发版（true 时自动补充 dev 渠道）
	DevTag       string                       `toml:"dev_tag"`       // 开发版默认滚动标签（如 dev；dev = true 时必填）
	Arch         []string                     `toml:"arch"`          // 支持架构
	Database     *appDatabaseRaw              `toml:"database"`      // 数据库关联声明（单组写法）
	Databases    []appDatabaseRaw             `toml:"databases"`     // 数据库关联声明（多组写法，如同时关联 PostgreSQL 与 Redis）
	AI           *appAIRaw                    `toml:"ai"`            // AI 平台账户绑定声明（安装时选择已验证账户）
	Permissions  *permissionRaw               `toml:"permissions"`   // 特殊权限声明（ipam-go 等：host 网络 / 能力 / 宿主机系统文件）
	EngineMirror string                       `toml:"engine_mirror"` // 安装后需初始化镜像加速的容器引擎：podman / kiri（空=不处理）
	Meta         map[string]map[string]string `toml:"meta"`          // 扩展元数据
}

// binaryRaw 二进制应用描述（type = binary 时必填）。
// 安装流程：下载 URL 指向的 .tar.gz 归档 → 解压到应用工作目录 → 按
// binary_path 定位可执行文件（chmod +x）→ 可选的软链接到 /usr/local/bin →
// 把 unit 写入 /etc/systemd/system/gopanel-<ident>.service → daemon-reload →
// enable/start，全程由 systemd 管理。
type binaryRaw struct {
	URL        string `toml:"url"`         // 下载地址（仅支持 .tar.gz 归档）
	BinaryPath string `toml:"binary_path"` // 解压后可执行文件的相对路径（相对解压根，禁止 ../ 越界）
	Symlink    bool   `toml:"symlink"`     // 是否软链接到 /usr/local/bin（便于直接在命令行调用）
	Unit       string `toml:"unit"`        // systemd 单元配置（[Unit] / [Service] 段；ExecStart 可引用绝对路径）
	VersionArg string `toml:"version_arg"` // 当前版本输出参数（如 -v / version）：探测实际运行版本用，空=不探测
}

// packageRaw 原生包应用描述（type = package 时必填）。
// 安装流程：按 types 与本机包管理器交集选格式 → 下载对应 deb/rpm →
// dpkg -i / rpm -Uvh 本地安装 → 服务由包自带 systemd 单元管理。types 必填。
type packageRaw struct {
	Types   []string `toml:"types"`   // 支持的包格式（仅 rpm / deb，必填，去重保序）
	Name    string   `toml:"name"`    // 系统包名（版本查询与卸载用）
	Service string   `toml:"service"` // 包自带 systemd 单元名（不含 .service）
	DebURL  string   `toml:"deb_url"` // .deb 下载地址模板
	RPMURL  string   `toml:"rpm_url"` // .rpm 下载地址模板
}

// permissionRaw 特殊权限声明原始结构：仅声明用途与清单，实际能力由 compose 模板
// 编写（面板不在安装时改写编排）；安装向导据此展示风险提示并要求用户确认。
// ipam-go 等授权型应用需要读取宿主机网卡 / 机器标识，需 host 网络与系统文件
// 只读挂载；ARP 扫描 / 在线监测需要 NET_RAW / NET_ADMIN 能力。
type permissionRaw struct {
	HostNetwork bool     `toml:"host_network"` // 使用 host 网络模式
	Privileged  bool     `toml:"privileged"`   // 特权容器
	CapAdd      []string `toml:"cap_add"`      // 附加内核能力（如 NET_RAW / NET_ADMIN）
	SystemFiles []string `toml:"system_files"` // 只读挂载的宿主机系统文件
	Description string   `toml:"description"`  // 权限用途说明
}

// appDatabaseRaw 数据库关联声明原始结构：应用安装时需要面板在指定类型的
// 已有数据库实例上创建库与账号，并把连接信息绑定到应用声明的变量名注入。
type appDatabaseRaw struct {
	Types    []string           `toml:"types"`    // 可关联的实例类型（mysql / mariadb；空缺省两者都支持）
	Type     string             `toml:"type"`     // 单值写法（等价于 types 单元素，便于简单声明）
	Name     string             `toml:"name"`     // 默认数据库名（用户安装时可改；空则取应用 ident）
	User     string             `toml:"user"`     // 默认数据库用户名（用户安装时可改；空则随机生成）
	Required bool               `toml:"required"` // 是否必须关联（false=可选：安装表单勾选「使用外部数据库」后才关联）
	Env      *appDatabaseEnvRaw `toml:"env"`      // 连接信息绑定的变量名（应用镜像读取的环境变量名各不相同时声明）
}

// appDatabaseEnvRaw 连接信息绑定的变量名原始结构（空槽位回退内置默认名 DB_*）。
type appDatabaseEnvRaw struct {
	Host     string `toml:"host"`     // 数据库地址绑定的变量名
	Port     string `toml:"port"`     // 端口绑定的变量名
	Name     string `toml:"name"`     // 数据库名绑定的变量名（如 IPAM_GO_DB_NAM）
	User     string `toml:"user"`     // 用户名绑定的变量名
	Password string `toml:"password"` // 密码绑定的变量名
}

// appAIRaw AI 平台账户绑定声明原始结构：安装向导只列已验证账户，
// 选择后由面板解密并按 Env 变量名注入应用环境。
type appAIRaw struct {
	Required bool         `toml:"required"` // 是否必须绑定账户
	Env      *appAIEnvRaw `toml:"env"`      // 注入变量名覆盖
}

type appAIEnvRaw struct {
	APIKey  string `toml:"api_key"`  // API Key 变量名
	BaseURL string `toml:"base_url"` // 服务地址变量名
	Model   string `toml:"model"`    // 模型名变量名
}

// channelRaw 版本类型（渠道）原始结构
type channelRaw struct {
	Name        string `toml:"name"`        // 渠道名
	Label       string `toml:"label"`       // 展示名
	Image       string `toml:"image"`       // 对应镜像
	Tag         string `toml:"tag"`         // 滚动标签（该渠道镜像 tag 固定为该值，如 dev；空=跟随安装版本）
	Description string `toml:"description"` // 渠道说明
	Default     bool   `toml:"default"`     // 是否缺省渠道
}

// optionRaw 安装参数原始结构
type optionRaw struct {
	Name        string            `toml:"name"`         // 变量名
	Key         string            `toml:"key"`          // 提交键名
	Label       string            `toml:"label"`        // 表单标签
	Type        string            `toml:"type"`         // 控件类型
	Default     any               `toml:"default"`      // 默认值
	Required    bool              `toml:"required"`     // 是否必填
	Recommended any               `toml:"recommended"`  // 推荐值
	Placeholder string            `toml:"placeholder"`  // 占位提示
	Description string            `toml:"description"`  // 字段说明
	Group       string            `toml:"group"`        // 参数分组
	Advanced    bool              `toml:"advanced"`     // 是否高级参数
	Pattern     string            `toml:"pattern"`      // 校验正则
	Min         *float64          `toml:"min"`          // 数值下限
	Max         *float64          `toml:"max"`          // 数值上限
	MinLength   *int              `toml:"min_length"`   // 密码最小长度（按字节；仅 password）
	MaxLength   *int              `toml:"max_length"`   // 密码最大长度（按字节；仅 password）
	Charset     string            `toml:"charset"`      // 密码允许字符集（alphanumeric / letters / digits / hex / base64）
	Options     []optionChoiceRaw `toml:"options"`      // 枚举候选项
	VisibleWhen string            `toml:"visible_when"` // 可见性依赖
}

// optionChoiceRaw 枚举候选项原始结构
type optionChoiceRaw struct {
	Value string `toml:"value"` // 选项值
	Label string `toml:"label"` // 展示名
}

// mountRaw 卷挂载原始结构。
// UID / GID 用 any 承载是为了同时接受数字与字符串两种 TOML 字面量：
//   - uid = 10001（整数）→ 规范化为 "10001"
//   - uid = "www-data"（字符串）→ 原样保留
//
// 统一规范化为字符串后再做合法字符校验（见 validateStoreOwnerKey），执行前在
// 面板所在宿主机解析为数字 ID。名称只允许英文字母、数字、下划线与中划线，
// 禁止其他特殊符号，避免安全问题。
type mountRaw struct {
	Host      string   `toml:"host"`      // 宿主机路径
	Container string   `toml:"container"` // 容器内路径
	ReadOnly  bool     `toml:"read_only"` // 是否只读
	UID       any      `toml:"uid"`       // 目标属主：数字 uid 或英文用户名（空=不调整属主）
	GID       any      `toml:"gid"`       // 目标属组：数字 gid 或英文组名（空=缺省取 uid）
	Sync      *syncRaw `toml:"sync"`      // 配置初始化：宿主机路径不存在时从容器补齐（空=不同步）
}

// syncRaw 配置初始化声明原始结构（`[volumes.sync]` 子表）：
// 应用镜像自带一份可用的默认配置，安装时宿主机路径若不存在（首次安装 /
// 用户挂载了空目录），面板从容器内指定路径取出这一份落到宿主机，
// 避免「必须先手工创建配置文件容器才能启动」。
// 已存在的宿主机文件一律不覆盖——用户改过的配置是用户资产。
type syncRaw struct {
	From     string `toml:"from"`     // 容器内源路径（文件或目录，必填）
	Skip     bool   `toml:"skip"`     // 是否跳过同步（应用作者显式关闭）
	Optional bool   `toml:"optional"` // 同步失败是否降级为告警（缺省 true：失败仅告警不中断安装）
	Require  bool   `toml:"require"`  // 同步失败是否中断安装（与 optional 互斥，显式声明时优先）
}

// portRaw 端口原始结构
type portRaw struct {
	Host        string `toml:"host"`        // 宿主机端口
	Container   string `toml:"container"`   // 容器内端口
	Protocol    string `toml:"protocol"`    // 协议
	Type        string `toml:"type"`        // 访问类型：http / https / tcp / udp（缺省 tcp；协议为 udp 时缺省 udp）
	Description string `toml:"description"` // 端口作用说明（必填，安装向导展示）
}

// networkRaw 自定义网络声明原始结构（`[[networks]]`）。
// 声明网络名 / 驱动 / 子网 / 网关，可选声明某服务的固定 IP；面板安装时把
// 声明注入编排文件顶层 networks:，并把固定 IP 写入对应服务的 networks 段。
type networkRaw struct {
	Name      string   `toml:"name"`       // 网络名（compose networks 键，必填）
	Driver    string   `toml:"driver"`     // 驱动（bridge / overlay，缺省 bridge）
	Subnet    string   `toml:"subnet"`     // IPAM 子网（CIDR，如 172.20.0.0/16）
	Gateway   string   `toml:"gateway"`    // 网关地址（可空）
	External  bool     `toml:"external"`   // 是否外部已存在网络（true 时不创建、不改配置）
	Service   string   `toml:"service"`    // 分配固定 IP 的服务名（可空）
	StaticIP  string   `toml:"static_ip"`  // 该服务的固定 IPv4（须落在 subnet 内，可空）
	AttachAll bool     `toml:"attach_all"` // 是否把该网络接入全部服务（跳过 network_mode 服务）
	Aliases   []string `toml:"aliases"`    // 该服务在此网络上的别名（容器名 DNS 互通）
	// Official 由面板在同步官方商店时写入（应用描述里手写无意义，会被规范化
	// 与校验丢弃重写）：标记该条声明是面板补写的，便于升级规范时替换。
	Official bool `toml:"official"`
}

// healthCheckRaw 健康检查原始结构：按服务声明，安装时注入编排的 healthcheck
// 段（服务已自带时跳过并告警），运行时状态判定感知容器健康。
type healthCheckRaw struct {
	Service     string `toml:"service"`      // 服务名（compose services 键，必填）
	Type        string `toml:"type"`         // http / cmd（缺省 http）
	Port        any    `toml:"port"`         // http：容器内探测端口（支持 ${VAR} 安装参数）
	Path        string `toml:"path"`         // http：探测路径（缺省 /health）
	Host        string `toml:"host"`         // http：探测地址（缺省 127.0.0.1）
	Command     string `toml:"command"`      // cmd：完整探测命令（在容器内执行）
	Interval    int    `toml:"interval"`     // 检查间隔秒（缺省 30）
	Timeout     int    `toml:"timeout"`      // 单次超时秒（缺省 10）
	Retries     int    `toml:"retries"`      // 判定不健康所需失败次数（缺省 3）
	StartPeriod int    `toml:"start_period"` // 启动宽限期秒（缺省 0）
}
