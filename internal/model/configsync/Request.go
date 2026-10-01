// Request.go 配置同步域的写操作请求体（入参）。
// 同步动作以查询参数（kind / dir）表达；配置文件编辑请求体见本文件。
package configsync

// ConfigFileSaveRequest 保存配置文件请求体（POST /config-sync/file）。
type ConfigFileSaveRequest struct {
	Kind    string `json:"kind"`    // 服务类型：nginx / openresty / caddy
	Path    string `json:"path"`    // 配置文件绝对路径（必须位于该服务的生效配置目录内）
	Content string `json:"content"` // 文件内容
	Force   bool   `json:"force"`   // 跳过语法校验强制保存（校验命令不可用时使用）
	// Target 落盘目标键（kind@run_mode[:container]，聚合视图使用）；
	// 非空时路径校验改为该目标的目录白名单，Kind 以目标的服务类型为准
	Target string `json:"target,omitempty"`
}

// ConfigFileReloadRequest 重载网站服务请求体（POST /config-sync/reload）。
type ConfigFileReloadRequest struct {
	Kind string `json:"kind"` // 服务类型：nginx / openresty / caddy
}

// ConfigFileSaveParams 目标范围保存参数（ConfigFileSaveForTarget 入参，
// 封装目录白名单与文件内容，避免超长参数列表）。
type ConfigFileSaveParams struct {
	Kind    string   // 服务类型：nginx / openresty / caddy
	Dirs    []string // 允许写入的目录白名单（目标站点目录）
	Path    string   // 配置文件绝对路径（必须位于白名单目录内）
	Content string   // 文件内容
	Force   bool     // 跳过语法校验强制保存
}
