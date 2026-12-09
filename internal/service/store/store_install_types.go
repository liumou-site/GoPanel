// store_install_types.go 商店应用安装 / 升级的对外结构体（安装计划、请求、结果）。
// 与 store_install.go 分离仅为控制单文件行数（门禁上限 250 行）；
// 安装计划构建见 store_install.go，实际执行见 store_apply.go。
package service

import (
	storedata "cnb.cool/liumou178/GoPanel/internal/model/store"
)

// StoreInstallResult 安装执行结果
type StoreInstallResult struct {
	Ident     string   `json:"ident"`      // 应用标识
	Type      string   `json:"type"`       // 部署类型：docker / binary
	Version   string   `json:"version"`    // 应用版本
	Compose   string   `json:"compose"`    // 渲染后的编排文件内容
	WorkDir   string   `json:"work_dir"`   // 落盘工作目录
	EnvFile   string   `json:"env_file"`   // 明文变量文件（统一规范落盘位置）
	Example   string   `json:"example"`    // 脱敏模板文件（.env.example）
	Vars      []string `json:"vars"`       // 本次安装使用的变量（KEY=VALUE 列表）
	Logs      string   `json:"logs"`       // 安装日志（挂载准备 + 启动输出）
	Executed  bool     `json:"executed"`   // 是否执行了启动（docker compose up -d）
	Edited    bool     `json:"edited"`     // 编排文件是否被用户在安装向导中手工编辑
	AppliedAt uint     `json:"applied_at"` // 落盘时间（Unix 秒）
	// AI 平台账户绑定（安装时选择；落库到 store_installed 的绑定列）
	AIAccountUuid string `json:"ai_account_uuid"`
	AIModel       string `json:"ai_model"`
	// InstallTask 该结果只是「安装任务已创建」的占位记录（记录状态置为 installing），
	// 真正的结果由安装任务结束时覆盖
	InstallTask bool `json:"-"`
	// InstalledAt 安装时间（Unix 秒）；0 表示取当前时间。一键更新时沿用原记录，
	// 避免卡片上的「已安装时长」被重置。
	InstalledAt uint `json:"-"`
	// DBLinks 安装时创建的数据库关联清单（任务结束后落库到安装记录，卸载时读取）
	DBLinks []*storedata.InstalledDBLink `json:"-"`
}

// StoreInstallPlan 安装计划（dry-run 时返回给前端预览）
type StoreInstallPlan struct {
	Ident    string               `json:"ident"`    // 应用标识
	Version  string               `json:"version"`  // 应用版本
	Compose  string               `json:"compose"`  // 渲染后的编排文件内容（docker 类型）
	EnvFile  string               `json:"env_file"` // 明文变量文件路径
	Vars     map[string]string    `json:"vars"`     // 本次使用的变量
	Warnings []string             `json:"warnings"` // 安装前的警告提示
	Mounts   []StoreMountPlan     `json:"mounts"`   // 安装前会准备权限的挂载目录
	Syncs    []StoreSyncOperation `json:"syncs"`    // 安装时从容器补齐的宿主机路径（配置初始化）
	Edited   bool                 `json:"edited"`   // 返回的编排文件是否为用户手工编辑内容

	// Binary 二进制应用的安装计划（type = binary 时输出；下载 / 解压 / 软链接 /
	// systemd 单元均为确认信息，Compose 恒为空）
	Binary *StoreBinaryPlan `json:"binary,omitempty"`

	// Package 原生包应用的安装计划（type = package 时输出；Compose 恒为空）
	Package *StorePackagePlan `json:"package,omitempty"`

	// Databases 数据库关联概要（应用声明了数据库关联且用户选择了实例时返回）
	Databases []StoreDatabaseLink `json:"databases,omitempty"`

	// AI 绑定概要（只含账户名、模型与变量名，绝不含密钥）
	AI *StorePlanAI `json:"ai,omitempty"`

	// EnvContent 统一规范下 .env 的最终明文内容（含已有条目与注释，按合并结果展示）；
	// ExampleFile 脱敏模板路径（.env.example）。
	EnvContent  string `json:"env_content"`  // .env 最终明文内容
	ExampleFile string `json:"example_file"` // 脱敏模板文件路径
	// EnvWritten 本次真正写入 .env 的键（值未变化的不计入）
	EnvWritten []string `json:"env_written"`

	// Permissions 应用声明的特殊权限（仅存在需确认项时输出，见 StorePermissions.Ptr）
	Permissions *StorePermissions `json:"permissions,omitempty"`

	// Offline 是否为离线安装（镜像/归档来自上传的安装包，不联网）
	Offline bool `json:"offline"`

	// PortConflicts 宿主机端口占用冲突（其它进程 / 容器占用应用声明的端口）：
	// dry-run 预览随 Warnings 展示，安装任务在落盘前据此中止（见 taskStepPortCheck）。
	PortConflicts []string `json:"port_conflicts,omitempty"`
}

// StoreBinaryPlan 二进制应用的安装计划（type = binary 时输出）。
// 除确认信息外无任何落盘内容：安装执行时下载 → 解压 → 配置二进制 → 注册
// systemd 单元，UnitFile 为单元落盘绝对路径（/etc/systemd/system 下）。
type StoreBinaryPlan struct {
	URL        string `json:"url"`         // 下载地址（.tar.gz 归档）
	BinaryPath string `json:"binary_path"` // 解压后可执行文件的相对路径
	Symlink    bool   `json:"symlink"`     // 是否软链接到 /usr/local/bin
	Unit       string `json:"unit"`        // systemd 单元配置（[Unit] / [Service] 段）
	UnitFile   string `json:"unit_file"`   // 单元落盘绝对路径
	WorkDir    string `json:"work_dir"`    // 解压与应用工作目录（绝对路径）

	// Offline 是否为离线安装（使用上传的压缩包而非 [binary] url 下载）
	Offline bool `json:"offline"`
}

// StorePackagePlan 原生包应用的安装计划（type = package 时输出）。
// 服务由包自带 systemd 单元管理，面板不写自定义 unit、不注入 .env。
type StorePackagePlan struct {
	Format      string `json:"format"`       // 包格式：deb / rpm
	Name        string `json:"name"`         // 系统包名
	Service     string `json:"service"`      // 包自带 systemd 单元名
	URL         string `json:"url"`          // 解析后的下载地址
	PackageFile string `json:"package_file"` // 本地落盘文件名（package.deb / package.rpm）
	Manager     string `json:"manager"`      // 本地包管理器：dpkg / rpm
	Version     string `json:"version"`      // 本次安装版本
	WorkDir     string `json:"work_dir"`     // 安装包落盘目录
}

// StoreApplyPort 安装端口与防火墙开放选项（参考 1Panel 安装表单的 allowPort）：
// HOST 支持 ${VAR} 安装参数占位（如 ${HTTP_PORT}），实际取 .env 变量值放行；
// Container 为应用声明的容器内端口，用于识别并裁剪安装向导中被删除的端口映射
// （空值仅兼容旧版提交：此时不裁剪编排，只按 HOST 放行 / 建上游）。
// Protocol 为 tcp / udp（空 = tcp）。
type StoreApplyPort struct {
	Host              string `json:"host"`                // 宿主机端口（支持 ${VAR}，如 ${HTTP_PORT}）
	Container         string `json:"container"`           // 容器内端口（应用声明，用于删除映射）
	Protocol          string `json:"protocol"`            // 协议（tcp / udp，空 = tcp）
	OpenFirewall      bool   `json:"open_firewall"`       // 是否同步在系统防火墙放行该端口
	CreateUpstream    bool   `json:"create_upstream"`     // 是否自动创建上游资产（与后端节点是两个独立资产）
	CreateBackendNode bool   `json:"create_backend_node"` // 是否自动创建后端节点资产
}

// StoreApplyRequest 安装/升级请求（由 handler 组装，避免 service 依赖 HTTP 层）
type StoreApplyRequest struct {
	Ident   string            // 应用标识
	Type    string            // 部署类型：docker / binary（空=取应用主类型；多类型应用安装时必须指定）
	Channel string            // 版本类型（渠道），空值表示取应用缺省渠道
	Values  map[string]string // 用户填写的变量值
	// Version 选定的版本 tag：二进制应用取源码仓库 Git tag，容器应用取镜像仓库
	// 实际 tag（两者不会串用）。非空时面板校验该 tag 命中对应列表后覆盖安装
	// 版本（STORE_APP_VERSION 与渠道镜像随之解析为该 tag）；空值时优先取平台
	// 最新 tag，平台不可用才回退应用描述版本
	Version     string
	Execute     bool   // 是否真正执行安装（false=仅 dry-run 预览）
	AutoStart   bool   // 是否安装后自动启动
	InstalledBy string // 执行安装的用户名
	// ComposeOverride 用户在安装向导第二步手工编辑后的编排文件内容（空=按模板渲染）
	ComposeOverride string
	// Databases 数据库关联信息（按声明组下标对应，见 StoreApplyDatabase.Index）
	Databases []StoreApplyDatabase
	// AI 平台账户绑定（由安装表单 ai_0_* 字段拆出，见 NormalizeAIRequest）
	AIAccountUuid string
	AIModel       string
	// CustomOptions 用户标记为「自定义取值」的参数键（select 类型脱离枚举自由输入，如自定义版本标签 5.7）
	CustomOptions []string
	// ExtraEnv 用户追加的自定义环境变量（并入 .env 与编排 environment）
	ExtraEnv []StoreEnvVar
	// Mounts 用户在安装向导中确认的挂载配置（含 spec 默认值与新增项；空 = 按 spec 声明原样处理）
	Mounts []StoreApplyMount
	// Ports 安装端口与防火墙开放选项（参考 1Panel 的 allowPort 交互）：
	// 按 app.toml [[ports]] 渲染，用户逐行选择是否同步在系统防火墙放行；
	// 非 nil 表示用户提交了有效的端口行集合（空数组 = 全部删除），后端据此
	// 裁剪编排中的 [[ports]] 映射并做端口占用检查；nil 表示旧版请求 / 首轮预览。
	Ports []StoreApplyPort
	// PermissionsConfirmed 用户是否已确认应用声明的特殊权限
	// （存在 [permissions] 声明时必须 true，否则拒绝安装）
	PermissionsConfirmed bool
	// Network 安装向导选择的容器网络：空 = 引擎默认网络（不注入任何自定义网络，
	// 容器落在 compose 项目默认网络）；gopanel-net = 面板自定义网络（external，
	// 分引擎网段）；其它值 = 已存在的同名网络（external 引用并接入全部服务）
	Network string
	// Offline 是否离线安装（由 handler 按仓库键推导，非请求参数）：
	// 为 true 时安装任务的镜像 / 归档数据来源切换为上传的离线包，不联网。
	Offline bool
	// Upgrade 是否为「一键更新」：参数沿用安装记录，只替换主程序 ——
	// docker 沿用现有编排文件、跳过数据库 / 配置初始化 / 上游等一次性资源；
	// binary 只替换可执行文件并保持原有运行状态。由 UpgradeStore 内部设置，
	// 不是对外请求参数。
	Upgrade bool
}
