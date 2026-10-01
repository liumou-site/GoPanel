// Responses.go 配置路径域的读操作响应体（出参）。
package configpath

// DetectResult 自动探测响应（GET /config-path/detect）。
type DetectResult struct {
	Detected map[string]string `json:"detected"` // 本次探测命中的路径
	Paths    Paths             `json:"paths"`    // 探测后的生效路径
}

// PathCandidate 单个路径的解析结果（含候选清单，便于前端展示与排错）
type PathCandidate struct {
	Key         string   `json:"key"`          // 路径键，如 nginx.config
	ServerKind  string   `json:"server_kind"`  // 服务类型：nginx / caddy
	PathKind    string   `json:"path_kind"`    // 路径类型：config / html
	Path        string   `json:"path"`         // 生效路径
	Source      string   `json:"source"`       // 生效来源：custom / auto / default
	AutoDetect  bool     `json:"auto_detect"`  // 是否由自动探测确定
	Exists      bool     `json:"exists"`       // 生效路径当前是否存在
	Candidates  []string `json:"candidates"`   // 自动探测候选（按优先级排序）
	DefaultPath string   `json:"default_path"` // 内置默认值
}

// ServicePaths 一套服务（nginx / caddy）的生效路径
type ServicePaths struct {
	ServerKind     string `json:"server_kind"`     // 服务类型
	ConfigDir      string `json:"config_dir"`      // 配置目录
	HTMLDir        string `json:"html_dir"`        // 站点目录
	ConfigSource   string `json:"config_source"`   // 配置目录来源
	HTMLSource     string `json:"html_source"`     // 站点目录来源
	ConfigDetected bool   `json:"config_detected"` // 配置目录是否来自自动探测
	HTMLDetected   bool   `json:"html_detected"`   // 站点目录是否来自自动探测
}

// Paths 面板生效的全部路径
type Paths struct {
	Nginx         ServicePaths             `json:"nginx"`          // Nginx状态
	OpenResty     ServicePaths             `json:"openresty"`      // OpenResty状态
	Caddy         ServicePaths             `json:"caddy"`          // Caddy状态
	Custom        map[string]string        `json:"custom"`         // 已保存的自定义路径
	Candidates    map[string][]string      `json:"candidates"`     // 各路径的自动探测候选清单
	Detail        map[string]PathCandidate `json:"detail"`         // 逐项解析明细
	AutoDetect    bool                     `json:"auto_detect"`    // 自动探测开关
	Detected      map[string]string        `json:"detected"`       // 本次自动探测命中的路径
	DetectedCount int                      `json:"detected_count"` // 自动探测命中数量
}
