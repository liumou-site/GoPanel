// Request.go 配置同步域的写操作请求体（入参）。
// 同步动作以查询参数（kind / dir）表达；配置文件编辑请求体见本文件。
package configsync

// ConfigFileSaveRequest 保存配置文件请求体（POST /config-sync/file）。
type ConfigFileSaveRequest struct {
	Kind    string `json:"kind"`    // 服务类型：nginx / openresty / caddy
	Path    string `json:"path"`    // 配置文件绝对路径（必须位于该服务的生效配置目录内）
	Content string `json:"content"` // 文件内容
	Force   bool   `json:"force"`   // 跳过语法校验强制保存（校验命令不可用时使用）
}

// ConfigFileReloadRequest 重载网站服务请求体（POST /config-sync/reload）。
type ConfigFileReloadRequest struct {
	Kind string `json:"kind"` // 服务类型：nginx / openresty / caddy
}
