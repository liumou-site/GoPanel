// Package config 负责全局配置的加载、校验与环境变量覆盖。
//
// 部署形态：
//   - 环境变量（GOPANEL_*）优先于配置文件，可无配置文件启动
//   - 宿主机：/etc/gopanel/config.toml 为固定主配置（TOML 格式），缺失时
//     程序在启动前按默认模板自动生成（见 defaults.go，HTTPS 默认开启）；
//     /etc 不可写时回退到安装目录 config/config.toml（相对工作目录）
//
// 配置文件路径由入口解析（见 internal/app/cli.go）：
// 环境变量 GOPANEL_CONFIG 优先于命令行参数 -config。
//
// 环境变量命名规则：GOPANEL_ + TOML 键名大写（`.` → `_`），例如
// server.port → GOPANEL_SERVER_PORT、db.database → GOPANEL_DB_DATABASE。
// 显式接线的变量清单见 env.go 与 bindings.go 的 applyEnvOverrides；只保留唯一
// GOPANEL_ 前缀写法，不再有历史别名或 1Panel 裸名兜底。
//
// 本包是移除 webcore 重构后的配置底座，解析统一使用 viper，不再引入 confl。
//
// 文件分工：
//   - config.go：常量 + Config/Server/Sys 结构
//   - load.go：Load 主流程
//   - validate.go：Validate 与默认值兜底
//   - db.go：DB/Options 结构与类型归一化
//   - dsn.go：连接地址、DSN 组装与连接摘要
//   - bindings.go：环境变量接线表与优先级
//   - snapshot.go：启动自检快照与配置摘要
//   - redact.go：日志脱敏
package config

const (
	// EtcConfigDir 宿主机系统配置目录（数据库等配置文件的标准存放位置）
	EtcConfigDir = "/etc/gopanel"
	// EtcConfigFile 宿主机系统配置文件（固定主配置；缺失时程序启动前自动生成，
	// 见 defaults.go 的 WriteDefaultConfig）
	EtcConfigFile = EtcConfigDir + "/config.toml"
	// DefaultConfigFile 「相对工作目录」配置文件（开发态与 /etc 不可写的
	// 安装目录形态：仅当 /etc/gopanel/config.toml 不存在而该文件存在时使用）
	DefaultConfigFile = "config/config.toml"
	// EnvPrefix 环境变量前缀，如 GOPANEL_SERVER_PORT、GOPANEL_DB_HOST
	EnvPrefix = "GOPANEL"
	// EnvConfigFile 指定配置文件路径的环境变量（优先于命令行参数 -config）
	EnvConfigFile = "GOPANEL_CONFIG"
	// EnvVersion 置为 1/true 时等价命令行 -version
	EnvVersion = "GOPANEL_VERSION"
	// DefaultPort 默认监听端口（与旧版一致）
	DefaultPort = 12395
	// DefaultDBType 未配置 db.type / GOPANEL_DB_TYPE 时的默认数据库类型。
	// 取 SQLite（单文件、零外部依赖），宿主机解压即可启动服务；
	// 需要 MySQL / PostgreSQL 时显式配置 db.type 或 DB_TYPE 覆盖。
	DefaultDBType = "sqlite"
	// DefaultSQLiteFile SQLite 未指定数据文件时的默认路径（相对工作目录）
	DefaultSQLiteFile = "data/gopanel.db"
	// DefaultDBPortMySQL MySQL / MariaDB 默认端口
	DefaultDBPortMySQL = 3306
	// DefaultDBPortPostgres PostgreSQL 默认端口
	DefaultDBPortPostgres = 5432
	// DefaultStatisticsPort 统计端默认监听端口（与面板端口分开，两种形态可同机部署）
	DefaultStatisticsPort = 12396
	// DefaultStatisticsURL 官方统计端地址（主程序默认上报目标，可经配置 / 环境变量改成自建端）
	DefaultStatisticsURL = "https://statistics.gopanel.liumou.site"
	// DefaultCNBRepo 统计端展示收藏 / Fork 的 CNB 仓库（owner/repo）
	DefaultCNBRepo = "liumou178/GoPanel"
	// DefaultGitHubRepo 统计端展示收藏 / Fork 的 GitHub 仓库（owner/repo）
	DefaultGitHubRepo = "liumou-site/GoPanel"
)

// Config 全局配置（对应 config.toml 结构）
type Config struct {
	// InstallDir 应用安装目录（绝对路径）：所有 data/... 相对路径的基准。
	// 启动时切换到该目录并把工作目录锚定到这里，保证从任意目录启动效果一致；
	// 留空表示沿用进程当前工作目录（开发态 / 无配置文件形态）。
	InstallDir string `mapstructure:"install_dir"`
	// Server HTTP 服务相关配置（监听端口、站点端口）
	Server Server `mapstructure:"server"`
	// DB 数据库连接配置（类型/账号/地址/库名/前缀等）
	DB DB `mapstructure:"db"`
	// Sys 系统级配置（运行环境标识）
	Sys Sys `mapstructure:"sys"`
	// Log 日志配置（目录 / 单文件上限 / 级别；环境变量 GOPANEL_LOG_* 优先）
	Log LogConfig `mapstructure:"log"`
	// Terminal 主机终端访问管控配置（[terminal] 段；仅能经 shell 修改）
	Terminal Terminal `mapstructure:"terminal"`
	// Desktop 宿主机桌面转发配置（[desktop] 段）
	Desktop Desktop `mapstructure:"desktop"`
	// FileManager 文件管理器边界配置（[filemanager] 段；仅能经 shell 修改）
	FileManager FileManager `mapstructure:"filemanager"`
	// PathGuard 服务端受控目录白名单追加项（[pathguard] 段；仅能经 shell 修改）
	PathGuard PathGuard `mapstructure:"pathguard"`
	// Bastion 堡垒机功能开关（[bastion] 段；仅能登录宿主机终端修改配置文件）
	Bastion Bastion `mapstructure:"bastion"`
	// Task 后台任务中心配置（[task] 段）
	Task TaskConfig `mapstructure:"task"`
	// Statistics 安装统计配置（[statistics] 段）：既是「统计端是否启用」的开关，
	// 也是面板自身「是否上报」与上报目标地址的配置
	Statistics Statistics `mapstructure:"statistics"`
	// ContainerEngine 容器引擎默认端点（[container_engine] 段）：仅作为 KV 未设置时的
	// 默认值，运行时可在「应用管理 → 容器管理 → 引擎」中切换 Docker / Kiri
	ContainerEngine ContainerEngine `mapstructure:"container_engine"`
	// GithubAccel 应用商店二进制应用的 GitHub 加速默认值（[github_accel] 段）；
	// 运行时以系统设置中保存的 KV 为准，这里只提供首次启动的默认候选与开关。
	GithubAccel GithubAccelConfig `mapstructure:"github_accel"`

	// ConfigFile 本次实际读取的配置文件路径（不含文件名以外的加工，仅用于日志展示）
	ConfigFile string `mapstructure:"-"`
	// ConfigFound 配置文件是否存在（false = 无配置文件形态，完全由环境变量 / 默认值驱动）
	ConfigFound bool `mapstructure:"-"`
}

// Server HTTP 服务配置
type Server struct {
	// Port 后端 API 监听端口（默认 12395，默认监听所有接口 0.0.0.0/::）
	Port int `mapstructure:"port"`
	// SiteURL 站点访问地址（域名 / 反向代理部署时的对外地址，如
	// https://panel.example.com）。仅用于「安装完成后打印访问地址」——
	// 该场景下用网卡 IP 拼出来的地址一律不通。留空按网卡 IP 逐个拼接。
	// 环境变量：GOPANEL_BASE_URL（与 `-se=URL` 同源）。
	SiteURL string `mapstructure:"site_url"`
	// SiteHTTP 站点 HTTP 端口（前端静态站，0 表示不单独监听）
	SiteHTTP int `mapstructure:"site_http_port"`
	// SiteHTTPS 站点 HTTPS 端口（0 表示不单独监听）
	SiteHTTPS int `mapstructure:"site_https_port"`
	// TLSEnable 面板端口是否以 HTTPS 直出 TLS（默认 true，HTTPS 强制开启）。
	// 只有显式写 false 才回 HTTP；开启后首次启动自动生成自建 CA 与服务端证书
	// （data/tls/，见 internal/service/tlscert），证书源可在后台「系统设置」切换；
	// 环境变量：GOPANEL_SERVER_TLS_ENABLE。
	TLSEnable bool `mapstructure:"tls_enable"`
	// CookieSecure 会话 Cookie 是否仅经 HTTPS 传输。
	// 默认 true（随 HTTPS 默认开启）；纯 HTTP / 内网部署需与 tls_enable = false
	// 一同显式关闭。环境变量：GOPANEL_SERVER_COOKIE_SECURE。
	CookieSecure bool `mapstructure:"cookie_secure"`
}

// Terminal 主机终端访问管控配置（config.toml [terminal] 段）。
// 宿主机终端等价 root Shell，准入名单刻意不走数据库 / 网页端：
// 只能登录宿主机 shell 修改配置文件，保存后数秒内热加载生效（无需重启），
// 网页端不提供修改入口。
type Terminal struct {
	// AllowIPs 允许访问宿主机终端的客户端 IP / CIDR 网段池（支持多个条目）：
	// 单 IP（192.168.1.10、::1）或网段（10.0.0.0/8、fd00::/8）。
	// 留空表示未授权任何来源 —— 终端拒绝所有访问（fail-closed）。
	// 环境变量 GOPANEL_TERMINAL_ALLOW_IPS（逗号分隔）优先。
	AllowIPs []string `mapstructure:"allow_ips"`
}

// Desktop 宿主机桌面转发配置（config.toml [desktop] 段）。
//
// 桌面等价于「坐在物理机前」，安全等级与宿主机终端相同：
// 访问准入复用 [terminal] allow_ips，本段只描述「转发到哪里、怎么转发」。
// 与其它访问管控段同口径：只能登录宿主机 shell 修改并重启面板生效。
type Desktop struct {
	// Enabled 是否启用远程桌面（默认 true；依赖缺失时自检失败但不影响其它功能）
	Enabled bool `mapstructure:"enabled"`
	// Display 目标 X11 显示号（默认 :0；本期仅支持本机 X11，不支持 Wayland）
	Display string `mapstructure:"display"`
	// VNCAddr 屏幕采集地址（默认 127.0.0.1:5900）：
	// 本机地址且未监听时由面板按需拉起 x11vnc；已监听则直接复用
	VNCAddr string `mapstructure:"vnc_addr"`
	// VNCAddrForGuacd guacd 视角的采集地址（默认留空 = 沿用 vnc_addr）。
	// guacd 跑在 docker 桥接网络的容器里时与面板不在同一个 netns，
	// 容器内的 127.0.0.1 指向容器自身，必须填容器能到达的宿主地址
	// （如 docker0 网关 172.17.0.1:5900，或 host.docker.internal:5900）。
	// 只有拼装 guacd 的 connect 参数用它；探测与拉起 x11vnc 仍用 VNCAddr。
	VNCAddrForGuacd string `mapstructure:"vnc_addr_for_guacd"`
	// VNCPassword 复用已运行的 VNC 服务时的连接口令（自动拉起时留空即随机生成）
	VNCPassword string `mapstructure:"vnc_password"`
	// AutoStartVNC 本机 VNC 未监听时是否由面板拉起 x11vnc（默认 true）
	AutoStartVNC bool `mapstructure:"auto_start_vnc"`
	// GuacdAddr 远程桌面网关 guacd 地址（默认 127.0.0.1:4822，需 ≥ 1.5.0）
	GuacdAddr string `mapstructure:"guacd_addr"`
}

// FileManager 文件管理器边界配置（config.toml [filemanager] 段）。
type FileManager struct {
	// Root 文件管理根目录（边界）：所有浏览 / 读写路径都必须落在其下。
	// 留空默认为安装目录下的 data/store（应用商店安装持久化目录），
	// 文件管理不再默认暴露面板配置、证书、数据库等运行期数据；
	// 需要查看系统级中间件配置时可显式指向 /etc/caddy 等目录，
	// 面向整个文件系统时显式配置为 "/"。
	// 环境变量 GOPANEL_FILE_MANAGER_ROOT 优先。
	Root string `mapstructure:"root"`
}

// PathGuard 服务端路径围栏的追加白名单（config.toml [pathguard] 段）。
//
// 服务端（非文件管理器）读取文件时一律走受控目录白名单：面板配置目录、
// 数据目录、托管中间件配置目录、系统配置目录等默认固定目录由启动时注入
// （见 internal/pkg/pathguard），此处只用于**追加**自定义目录 ——
// 例如把站点根目录放到 /srv/www，又需要面板侧读改。
// 与 [filemanager]/[terminal] 同口径：只能登录宿主机 shell 改，网页端无入口；
// 保存后数秒内热加载生效（无需重启）。
// 环境变量 GOPANEL_PATHGUARD_DIRS（逗号分隔，追加在配置文件之前）。
type PathGuard struct {
	// Dirs 追加白名单目录（TOML 数组，须为绝对路径；相对路径会被忽略并告警）
	Dirs []string `mapstructure:"dirs"`
}

// Bastion 堡垒机功能开关（config.toml [bastion] 段）。
//
// 堡垒机允许面板直接使用托管凭据向受管主机发起 SSH，属于横向移动的高风险
// 入口，默认 fail-closed 关闭。该开关刻意不提供网页端 / API / 文件管理入口：
// 开启必须登录宿主机后台终端编辑配置文件（配置本身受 ProtectFile 保护），
// 保存后由配置热加载数秒内生效；关闭时会立即终止全部在线堡垒机会话并作废
// 未使用票据。环境变量 GOPANEL_BASTION_ENABLED（同为 shell 级配置）优先。
type Bastion struct {
	// Enabled 是否启用堡垒机功能（默认 false）。
	Enabled bool `mapstructure:"enabled"`
}

// Sys 系统配置
type Sys struct {
	// Env 运行环境标识（如 dev / production），影响日志与调试行为
	Env string `mapstructure:"env"`
}

// TaskConfig 后台任务中心配置（config.toml [task] 段）。
//
// 任务日志已从数据库行内文本改为独立文件（data/task-log/<id>_<类型>.task，
// 见 internal/service/tasklog）：前端直接读文件实时渲染进度，拉取超大镜像
// 时不必等任务结束；这里只控制目录内保留多少份 —— 超出按修改时间删最旧。
type TaskConfig struct {
	// MaxLogFiles 任务日志文件保留份数，默认 200（<=0 视为默认值）。
	// 环境变量 GOPANEL_TASK_MAX_LOG_FILES 优先。
	MaxLogFiles int `mapstructure:"max_log_files"`
}

// Statistics 安装统计配置（config.toml [statistics] 段）。
//
// 统计端与面板是两个入口、两个二进制（统计端见 cmd/statistics）：
//   - 面板：按 [statistics] 的共享开关向 RemoteURL 上报版本号 / 架构 /
//     已安装应用清单，不采集任何业务数据，也不对外提供统计页；
//   - 统计端（GoPanel-statistics）：只读 Port 作为监听端口，提供公共统计页 +
//     /api/statistics/*，没有管理员账号。
//
// 数据共享默认**开启**，管理员可在「系统设置 → 数据共享」关闭；
// 关闭后不再上报（已上报的聚合数据不会因此删除）。
type Statistics struct {
	// Port 统计端监听端口（默认 12396）。仅统计端二进制使用；
	// 面板不监听该端口，保留字段是为了两个入口共用同一份配置结构。
	// 环境变量 GOPANEL_STATISTICS_PORT 优先。
	Port int `mapstructure:"port"`
	// Share 数据共享总开关（默认 true）：关闭后主程序不再向任何统计端上报。
	// 环境变量 GOPANEL_STATISTICS_SHARE（false/0/off）优先。
	Share bool `mapstructure:"share"`
	// RemoteURL 上报目标统计端地址（默认官方 https://statistics.gopanel.liumou.site）；
	// 自建统计端时改成自己的地址。留空视为不上报。
	// 环境变量 GOPANEL_STATISTICS_REMOTE_URL 优先。
	RemoteURL string `mapstructure:"remote_url"`
	// CNBRepo 统计端展示收藏 / Fork 的 CNB 仓库（owner/repo，默认 liumou178/GoPanel）。
	// 环境变量 GOPANEL_STATISTICS_CNB_REPO 优先。
	CNBRepo string `mapstructure:"cnb_repo"`
	// GitHubRepo 统计端展示收藏 / Fork 的 GitHub 仓库（owner/repo，默认 liumou-site/GoPanel）。
	// 环境变量 GOPANEL_STATISTICS_GITHUB_REPO 优先。
	GitHubRepo string `mapstructure:"github_repo"`
}

// ContainerEngine 容器引擎默认配置（config.toml [container_engine] 段）。
// 这里的端点只作为 KV 未配置时的默认值；DOCKER_HOST 环境变量优先级最高。
type ContainerEngine struct {
	// Type 默认引擎类型：docker / kiri / podman / nerdctl / lxc（默认 docker）。
	Type string `mapstructure:"type"`
	// Endpoint 默认引擎地址（默认 unix:///var/run/docker.sock）。
	Endpoint string `mapstructure:"endpoint"`
}

// GithubAccelConfig 二进制应用 GitHub 加速默认值（config.toml [github_accel] 段）。
// 与 [container_engine] 一样只是默认值层：系统设置保存的 KV 优先。
type GithubAccelConfig struct {
	Enabled                bool     `mapstructure:"enabled"`
	MirrorAPIURL           string   `mapstructure:"mirror_api_url"`
	Mirrors                []string `mapstructure:"mirrors"`
	ProbeIntervalMinutes   int      `mapstructure:"probe_interval_minutes"`
	DownloadTimeoutSeconds int      `mapstructure:"download_timeout_seconds"`
	RaceDownload           bool     `mapstructure:"race_download"`
}

// Log 日志配置（config.toml [log] 段）。
// 全部字段可省略：省略项使用内置默认值；同名环境变量（GOPANEL_LOG_*）优先。
type LogConfig struct {
	// Dir 日志文件目录（默认 /var/log/gopanel，不可写自动回退 data/logs）
	Dir string `mapstructure:"dir"`
	// MaxSizeMB 单日志文件上限（MB），默认 20；超过后按「原名.时间戳.log」轮转
	MaxSizeMB int `mapstructure:"max_size_mb"`
	// Level 终端日志级别（debug / info / warn / error），默认 info
	Level string `mapstructure:"level"`
	// FileLevel 文件日志级别，默认 debug（比终端详尽，便于事后追溯）
	FileLevel string `mapstructure:"file_level"`
}
