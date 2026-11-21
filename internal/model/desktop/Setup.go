// Setup.go 远程桌面「一键快捷配置」的请求 / 响应类型。
//
// 与读操作响应（Responses.go）同包：快捷配置是一次性的安装编排，
// 不进入数据库，进度由后台任务（internal/service/task）承载，这里只定义
// 「预检计划」与「创建任务」的出入参，供 handler 与前端对齐字段。
package desktop

// SetupComponent 一项待安装 / 已安装的依赖组件（确认弹窗逐项展示）。
type SetupComponent struct {
	Key         string   `json:"key"`                   // 组件标识：x11_desktop / x11vnc / guacd
	Label       string   `json:"label"`                 // 组件名（中文）
	Required    bool     `json:"required"`              // 是否为远程桌面必需
	Installed   bool     `json:"installed"`             // 当前是否已满足（决定任务是否跳过安装）
	Description string   `json:"description"`           // 用途说明
	Commands    []string `json:"commands"`              // 实际会执行的命令（确认弹窗展示用）
	WeightMB    int      `json:"weight_mb,omitempty"`   // 大致体积（仅桌面环境较大，用于风险提示）
	StoreIdent  string   `json:"store_ident,omitempty"` // 应用商店应用标识（非空表示由商店提供，前端据此跳转安装页）
}

// SetupPlan 一键配置预检结果（GET /desktop/setup/plan）。
//
// 设计上只做「读」与短超时命令（LookPath / guacd -v），
// 任何重活都推迟到 POST /desktop/setup 创建的后台任务里执行。
// guacd 由「应用商店」的 guacd 应用提供，这里只探测其状态。
type SetupPlan struct {
	Supported  bool             `json:"supported"`             // 是否支持快捷配置（root + 有适配脚本支持的包管理器 + bash，多发行版）
	Root       bool             `json:"root"`                  // 面板是否以 root 运行
	OSName     string           `json:"os_name"`               // 发行版名称（PRETTY_NAME）
	OSFamily   string           `json:"os_family"`             // debian / ubuntu / rhel / other
	Reason     string           `json:"reason,omitempty"`      // 不支持时的原因（按钮禁用文案来源）
	ConfigFile string           `json:"config_file,omitempty"` // 将写入的配置文件路径（空表示纯环境变量形态）
	Components []SetupComponent `json:"components"`            // 组件清单（含命令与已装状态）
	Warnings   []string         `json:"warnings,omitempty"`    // 风险提示（体积 / 显示管理器 / 商店引导等）
}

// SetupRequest 创建配置任务的入参。
type SetupRequest struct {
	// Force 忽略已装状态强制重装（默认 false：已满足的组件跳过，仅补缺失）。
	Force bool `json:"force,omitempty"`
}

// SetupTaskResult 创建任务响应（POST /desktop/setup）。
type SetupTaskResult struct {
	TaskID string    `json:"task_id"`        // 后台任务 ID（交给 TaskProgress 轮询）
	Plan   SetupPlan `json:"plan,omitempty"` // 同步回带计划，便于前端不二次拉取
}
