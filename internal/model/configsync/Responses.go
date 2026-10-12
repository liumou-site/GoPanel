// Responses.go 配置同步域的读操作响应体（出参）。
package configsync

import "cnb.cool/liumou_site/Panel/GoPanel/internal/model/configpath"

// ScanResult 本地配置扫描响应（GET /config-sync/scan）。
type ScanResult struct {
	Dir      string            `json:"dir"`       // 目录
	Kind     string            `json:"kind"`      // 部署方式
	Targets  []*Target         `json:"targets"`   // 同步目标列表
	Paths    configpath.Paths  `json:"paths"`     // 路径配置
	Files    []*LocalFile      `json:"files"`     // 文件列表
	ScanDirs map[string]string `json:"scan_dirs"` // 扫描目录映射
}

// LocalFile 本地配置文件摘要
type LocalFile struct {
	File       string `json:"file"`            // 文件名
	Kind       string `json:"kind"`            // 服务类型：nginx / caddy
	Dir        string `json:"dir"`             // 所在配置目录（生效路径）
	SizeBytes  int64  `json:"size_bytes"`      // 字节数
	SiteCount  int    `json:"site_count"`      // 解析出的站点数
	Importable bool   `json:"importable"`      // 是否存在可增量导入的站点
	Error      string `json:"error,omitempty"` // 错误信息
}

// Result 同步结果摘要
type Result struct {
	ImportedProxies int      `json:"imported_proxies"`  // 新增的代理数
	SkippedProxies  int      `json:"skipped_proxies"`   // 因重名跳过的代理数
	ImportedFiles   int      `json:"imported_files"`    // 新写出的配置文件数
	SkippedFiles    int      `json:"skipped_files"`     // 因内容不一致跳过的文件数
	UnchangedFiles  int      `json:"unchanged_files"`   // 内容已一致、无需重写的文件数（幂等）
	Files           []string `json:"files,omitempty"`   // 涉及的文件名
	Targets         []string `json:"targets,omitempty"` // 本次涉及的生效配置目录
	Errors          []string `json:"errors,omitempty"`  // 读取失败的文件（不中断整体同步）
}

// Target 一次同步的目标（目录 + 服务类型 + 路径来源）
type Target struct {
	Kind    string `json:"kind"`        // 服务类型：nginx / caddy
	Dir     string `json:"dir"`         // 生效的配置目录
	Source  string `json:"source"`      // 路径来源：custom / auto / default
	Auto    bool   `json:"auto"`        // 是否由自动探测确定
	Exists  bool   `json:"exists"`      // 目录是否存在
	HTMLDir string `json:"html_dir"`    // 该服务的站点(html)目录
	HTMLSrc string `json:"html_source"` // 站点目录来源
}

// ConfigFileListResult 配置文件列表响应（GET /config-sync/files）。
type ConfigFileListResult struct {
	Kind   string            `json:"kind"`   // 服务类型（all = 聚合全部已安装服务目标）
	Dir    string            `json:"dir"`    // 生效配置目录（聚合模式为空）
	Exists bool              `json:"exists"` // 目录当前是否存在
	List   []*ConfigFileInfo `json:"list"`   // 文件列表（主配置置顶）
	// Target 聚合模式下所属的落盘目标键（kind@run_mode[:container]）；单服务列表为空
	Target string `json:"target,omitempty"`
}

// ConfigFileInfo 可在线编辑的配置文件条目（GET /config-sync/files）。
type ConfigFileInfo struct {
	Path    string `json:"path"`    // 绝对路径（生效配置目录视角）
	Name    string `json:"name"`    // 文件名
	IsMain  bool   `json:"is_main"` // 是否为主配置文件（nginx.conf / Caddyfile）
	Size    int64  `json:"size"`    // 字节数
	Updated int64  `json:"updated"` // 修改时间（Unix 秒）
	Kind    string `json:"kind"`    // 服务类型
	Dir     string `json:"dir"`     // 所在配置目录
	Exists  bool   `json:"exists"`  // 目录当前是否存在
	// Target / TargetLabel 所属落盘目标（kind@run_mode[:container]）与展示名；
	// 聚合列表（kind=all）中标识条目归属（原生 / 某容器），单服务列表为空
	Target      string `json:"target,omitempty"`
	TargetLabel string `json:"target_label,omitempty"`
}

// ConfigFileContent 配置文件内容（GET /config-sync/file）。
type ConfigFileContent struct {
	Path    string `json:"path"`    // 绝对路径
	Content string `json:"content"` // 文件内容
	IsMain  bool   `json:"is_main"` // 是否为主配置文件
	Updated int64  `json:"updated"` // 修改时间（Unix 秒）
	Kind    string `json:"kind"`    // 服务类型
}

// ConfigFileSaveResult 保存配置文件结果（POST /config-sync/file）。
type ConfigFileSaveResult struct {
	Path           string `json:"path"`            // 保存的文件路径
	Backup         string `json:"backup"`          // 修改前的备份文件路径（新文件为空）
	Validated      bool   `json:"validated"`       // 是否执行了语法校验
	ValidatePassed bool   `json:"validate_passed"` // 语法校验是否通过
	ValidateOutput string `json:"validate_output"` // 校验命令输出（通过时为空/提示信息）
	Reloaded       bool   `json:"reloaded"`        // 是否已触发服务重载
}
