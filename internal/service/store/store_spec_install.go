// store_spec_install.go 应用描述的「安装期声明」：二进制部署、数据库关联与 AI 绑定。
//
// 从 store_spec.go 拆出（单文件行数门禁 300 行）：那份只保留描述主体
// （StoreAppSpec 及渠道 / 参数等通用声明），安装期才用到的三类声明独立成文。
package service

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
	// VersionArg 当前版本输出参数（如 -v / version）：面板执行
	// <binary_path> <version_arg> 并从输出里提取实际版本，用于「可升级」判定与
	// 当前版本展示 —— 应用内自更新后安装记录仍是旧版本，只靠记录会误判可升级。
	// 空串表示不探测，判定回退安装记录版本。
	VersionArg string `json:"version_arg"`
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

// StoreAI 应用的 AI 平台账户绑定声明（app.toml 的 [ai] 段）。
// 安装时从「已验证」账户中选择，按 Env 指定的变量名把密钥、地址与模型注入 .env。
type StoreAI struct {
	Required bool       `json:"required"` // 是否必须绑定账户（false=可选，不选择时不注入）
	Env      StoreAIEnv `json:"env"`      // 注入变量名覆盖；空槽位回退平台 EnvKey 与标准名
}

// StoreAIEnv AI 绑定注入的变量名（空槽位取平台 EnvKey / OPENAI_* 默认值）。
type StoreAIEnv struct {
	APIKey  string `json:"api_key"`  // API Key 变量名（空=平台 EnvKey，再回退 OPENAI_API_KEY）
	BaseURL string `json:"base_url"` // 服务地址变量名（空=OPENAI_BASE_URL）
	Model   string `json:"model"`    // 模型名变量名（空=AI_MODEL）
}
