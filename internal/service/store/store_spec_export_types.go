// store_spec_export_types.go app.toml 反向序列化的输出结构定义。
//
// 字段名与解析端 appFileRaw（store_spec_raw.go）一一对应，保证导出文件能被
// ParseStoreApp 原样解析回来；本文件只有结构声明，写回逻辑见 store_spec_export.go。
package service

// exportSpecFile app.toml 输出结构（与 appFileRaw 字段名一一对应）。
// 仅导出有内容的字段（omitempty），空声明不写键，保持文件整洁。
type exportSpecFile struct {
	Schema   string `toml:"schema,omitempty"`
	Ident    string `toml:"ident"`
	Name     string `toml:"name,omitempty"`
	Version  string `toml:"version"`
	Category string `toml:"category,omitempty"`
	// Type 应用类型：单类型写字符串、多类型写数组（与解析端 appFileRaw.Type any 同口径）
	Type         any                 `toml:"type"`
	Icon         string              `toml:"icon,omitempty"`
	Website      string              `toml:"website,omitempty"`
	Homepage     string              `toml:"homepage,omitempty"`
	Repository   string              `toml:"repository,omitempty"`
	OpenSource   bool                `toml:"open_source,omitempty"`
	License      string              `toml:"license,omitempty"`
	Author       string              `toml:"author,omitempty"`
	AuthorURL    string              `toml:"author_url,omitempty"`
	Publisher    string              `toml:"publisher,omitempty"`
	PublisherURL string              `toml:"publisher_url,omitempty"`
	Summary      string              `toml:"summary,omitempty"`
	Description  string              `toml:"description,omitempty"`
	Tags         []string            `toml:"tags,omitempty"`
	Updated      string              `toml:"updated,omitempty"`
	Compose      string              `toml:"compose,omitempty"`
	Binary       *exportBinary       `toml:"binary,omitempty"`
	Package      *exportPackage      `toml:"package,omitempty"`
	Options      []exportOption      `toml:"options,omitempty"`
	Volumes      []exportMount       `toml:"volumes,omitempty"`
	Ports        []exportPort        `toml:"ports,omitempty"`
	HealthChecks []exportHealthCheck `toml:"healthchecks,omitempty"`
	Networks     []exportNetwork     `toml:"networks,omitempty"`
	Requires     []string            `toml:"requires,omitempty"`
	Channels     []exportChannel     `toml:"channels,omitempty"`
	Arch         []string            `toml:"arch,omitempty"`
	Dev          bool                `toml:"dev,omitempty"`
	DevTag       string              `toml:"dev_tag,omitempty"`
	Databases    []exportDatabase    `toml:"databases,omitempty"`
	AI           *exportAI           `toml:"ai,omitempty"`
	Permissions  *exportPermissions  `toml:"permissions,omitempty"`
	EngineMirror string              `toml:"engine_mirror,omitempty"`
}

// exportAI [ai] 段输出结构（字段名与 appAIRaw 对应）
type exportAI struct {
	Required bool         `toml:"required,omitempty"`
	Env      *exportAIEnv `toml:"env,omitempty"`
}

type exportAIEnv struct {
	APIKey  string `toml:"api_key,omitempty"`
	BaseURL string `toml:"base_url,omitempty"`
	Model   string `toml:"model,omitempty"`
}

// exportBinary [binary] 段输出结构（字段名与 binaryRaw 对应）
type exportBinary struct {
	URL        string `toml:"url,omitempty"`         // 下载地址（仅在线安装使用，离线安装忽略）
	BinaryPath string `toml:"binary_path"`           // 解压后可执行文件的相对路径
	Symlink    bool   `toml:"symlink,omitempty"`     // 是否软链接到 /usr/local/bin
	Unit       string `toml:"unit,omitempty"`        // systemd 单元配置
	VersionArg string `toml:"version_arg,omitempty"` // 当前版本输出参数（探测实际运行版本）
}

// exportPackage [package] 段输出结构（字段名与 packageRaw 对应）。
type exportPackage struct {
	Types   []string `toml:"types"`   // 支持的包格式（rpm / deb，必填）
	Name    string   `toml:"name"`    // 系统包名
	Service string   `toml:"service"` // 包自带 systemd 单元名
	DebURL  string   `toml:"deb_url,omitempty"`
	RPMURL  string   `toml:"rpm_url,omitempty"`
}

// exportOption options 段输出结构（字段名与 optionRaw 对应）
type exportOption struct {
	Name        string               `toml:"name,omitempty"`
	Key         string               `toml:"key"`
	Label       string               `toml:"label,omitempty"`
	Type        string               `toml:"type,omitempty"`
	Default     any                  `toml:"default,omitempty"`
	Required    bool                 `toml:"required,omitempty"`
	Recommended string               `toml:"recommended,omitempty"`
	Placeholder string               `toml:"placeholder,omitempty"`
	Description string               `toml:"description,omitempty"`
	Group       string               `toml:"group,omitempty"`
	Advanced    bool                 `toml:"advanced,omitempty"`
	Pattern     string               `toml:"pattern,omitempty"`
	Min         *float64             `toml:"min,omitempty"`
	Max         *float64             `toml:"max,omitempty"`
	MinLength   *int                 `toml:"min_length,omitempty"`
	MaxLength   *int                 `toml:"max_length,omitempty"`
	Charset     string               `toml:"charset,omitempty"`
	Options     []exportOptionChoice `toml:"options,omitempty"`
	VisibleWhen string               `toml:"visible_when,omitempty"`
}

// exportOptionChoice 枚举候选项输出结构
type exportOptionChoice struct {
	Value string `toml:"value"`
	Label string `toml:"label,omitempty"`
}

// exportMount volumes 段输出结构（字段名与 mountRaw 对应；uid / gid 以字符串
// 承载，数字 ID 与英文名称两种写法解析端都能识别）
type exportMount struct {
	Host      string `toml:"host"`
	Container string `toml:"container"`
	ReadOnly  bool   `toml:"read_only,omitempty"`
	UID       string `toml:"uid,omitempty"`
	GID       string `toml:"gid,omitempty"`
}

// exportPort ports 段输出结构
type exportPort struct {
	Host        string `toml:"host"`
	Container   string `toml:"container,omitempty"`
	Protocol    string `toml:"protocol,omitempty"`
	Type        string `toml:"type,omitempty"`
	Description string `toml:"description"`
}

// exportHealthCheck healthchecks 段输出结构
type exportHealthCheck struct {
	Service     string `toml:"service"`
	Type        string `toml:"type,omitempty"`
	Port        string `toml:"port,omitempty"`
	Path        string `toml:"path,omitempty"`
	Host        string `toml:"host,omitempty"`
	Command     string `toml:"command,omitempty"`
	Interval    int    `toml:"interval,omitempty"`
	Timeout     int    `toml:"timeout,omitempty"`
	Retries     int    `toml:"retries,omitempty"`
	StartPeriod int    `toml:"start_period,omitempty"`
}

// exportNetwork networks 段输出结构
type exportNetwork struct {
	Name      string   `toml:"name"`
	Driver    string   `toml:"driver,omitempty"`
	Subnet    string   `toml:"subnet,omitempty"`
	Gateway   string   `toml:"gateway,omitempty"`
	External  bool     `toml:"external,omitempty"`
	Service   string   `toml:"service,omitempty"`
	StaticIP  string   `toml:"static_ip,omitempty"`
	AttachAll bool     `toml:"attach_all,omitempty"`
	Aliases   []string `toml:"aliases,omitempty"`
}

// exportChannel channels 段输出结构
type exportChannel struct {
	Name        string `toml:"name"`
	Label       string `toml:"label,omitempty"`
	Image       string `toml:"image,omitempty"`
	Tag         string `toml:"tag,omitempty"`
	Description string `toml:"description,omitempty"`
	Default     bool   `toml:"default,omitempty"`
}

// exportDatabase databases 段输出结构（Env 空槽位全部省略，解析端回退内置名）
type exportDatabase struct {
	Types    []string           `toml:"types,omitempty"`
	Name     string             `toml:"name,omitempty"`
	User     string             `toml:"user,omitempty"`
	Required bool               `toml:"required,omitempty"`
	Env      *exportDatabaseEnv `toml:"env,omitempty"`
}

// exportDatabaseEnv 数据库连接信息绑定的变量名输出结构
type exportDatabaseEnv struct {
	Host     string `toml:"host,omitempty"`
	Port     string `toml:"port,omitempty"`
	Name     string `toml:"name,omitempty"`
	User     string `toml:"user,omitempty"`
	Password string `toml:"password,omitempty"`
}

// exportPermissions permissions 段输出结构
type exportPermissions struct {
	HostNetwork bool     `toml:"host_network,omitempty"`
	Privileged  bool     `toml:"privileged,omitempty"`
	CapAdd      []string `toml:"cap_add,omitempty"`
	SystemFiles []string `toml:"system_files,omitempty"`
	Description string   `toml:"description,omitempty"`
}
