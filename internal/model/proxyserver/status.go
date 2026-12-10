// Package proxyserverdata 网站服务（nginx / caddy）运行状态与默认服务模型。
package proxyserverdata

import servicemgr "cnb.cool/liumou178/GoPanel/internal/model/servicemgr"

// ServerStatus 单个服务（nginx / openresty / caddy）的状态。
//
// 安装形态两种都算「已安装」：宿主机二进制/进程（native）与 Docker 容器
// （docker，应用商店或自建编排启动的容器）。RunMode 指出当前展示的形态，
// 容器形态额外带容器名与镜像（版本参考），供前端标注「容器 xxx」。
type ServerStatus struct {
	Installed bool               `json:"installed"` // 已安装（宿主机二进制或容器存在）
	Running   bool               `json:"running"`   // 运行中（宿主机进程或容器 running）
	RunMode   servicemgr.RunMode `json:"run_mode"`  // 运行形态：native / docker（空=未安装）
	Container string             `json:"container"` // 容器名（docker 形态）
	Image     string             `json:"image"`     // 容器镜像（docker 形态，版本参考）
}

// Status 网站服务状态总览。
type Status struct {
	Nginx     ServerStatus `json:"nginx"`     // Nginx状态
	OpenResty ServerStatus `json:"openresty"` // OpenResty状态
	Caddy     ServerStatus `json:"caddy"`     // Caddy状态
}

// ServerStatusResult 服务状态 + 默认服务结果。
type ServerStatusResult struct {
	Status  Status `json:"services"` // 状态
	Default string `json:"default"`  // 当前默认服务：nginx / openresty / caddy / 空（未设置且需用户选择）
	Auto    bool   `json:"auto"`     // 默认服务是否由自动检测设置（仅一个服务运行）
}

// SaveDefaultRequest 设置默认服务的请求体。
type SaveDefaultRequest struct {
	Server string `json:"server"` // nginx / openresty / caddy / 空（清除自定义，恢复自动）
}

// ConfigPreviewResult 网站配置预览/导出结果。
type ConfigPreviewResult struct {
	Content  string `json:"content"`  // 配置内容
	Type     string `json:"type"`     // nginx / caddy
	FileName string `json:"filename"` // 建议文件名（<名称>.conf / <名称>.caddyfile）
}

// ConfigApplyRequest 站点配置落盘请求。
type ConfigApplyRequest struct {
	// Target 落盘目标键（webserver.Target.Key()，如 nginx@native / openresty@docker:openresty）
	Target string `json:"target"`
}

// ConfigApplyResult 单个站点落盘结果。
type ConfigApplyResult struct {
	ProxyID  uint               `json:"proxy_id"`  // 站点 ID（全量落盘时带回）
	Target   string             `json:"target"`    // 目标键
	Kind     string             `json:"kind"`      // nginx / openresty / caddy
	RunMode  servicemgr.RunMode `json:"run_mode"`  // native / docker
	ConfFile string             `json:"conf_file"` // 落盘文件（宿主机路径）
	Reloaded bool               `json:"reloaded"`  // 是否已重载服务
	Warning  string             `json:"warning"`   // 落盘成功的伴随提示
}

// ConfigApplyAllResult 全量落盘结果（数据库中全部站点 → 目标服务）。
type ConfigApplyAllResult struct {
	Target    string               `json:"target"`    // 目标键
	ConfDir   string               `json:"conf_dir"`  // 写入目录
	Applied   int                  `json:"applied"`   // 本次写出的站点数
	Unchanged int                  `json:"unchanged"` // 内容一致未重写的站点数
	Failed    int                  `json:"failed"`    // 渲染/写出失败的站点数
	Reloaded  bool                 `json:"reloaded"`  // 是否已重载服务
	Errors    []string             `json:"errors"`    // 失败明细
	Results   []*ConfigApplyResult `json:"results"`   // 逐站点结果
}
