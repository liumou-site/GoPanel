// logs.go 容器 / 编排日志域的数据结构（REST 拉取与 WS 流式追踪共用）。
package container

// LogQuery 容器 / 编排日志查询参数。
//
// 参数面参考 1Panel 容器日志：末尾行数（tail）、时间范围（since 预设 + until）、
// 时间戳显示（timestamps）、实时追踪（follow，仅 WS 流生效）。
type LogQuery struct {
	// Type 日志类型：container（单容器）或 compose（编排项目）
	Type string `json:"type"`
	// Container 容器 ID 或名称（Type=container 时必填）
	Container string `json:"container"`
	// Compose 编排项目名（Type=compose 时必填）
	Compose string `json:"compose"`
	// Endpoint 编排项目所属引擎端点（Type=compose 且多引擎聚合时必填）
	Endpoint string `json:"endpoint,omitempty"`
	// Tail 返回末尾行数（0 = 全部）
	Tail int `json:"tail"`
	// Since 起始时间：预设（all / 24h / 4h / 1h / 10m）、RFC3339 或 Unix 秒
	Since string `json:"since"`
	// Until 截止时间：RFC3339 或 Unix 秒（空 = 到现在）
	Until string `json:"until"`
	// Timestamps 是否在每行前显示守护进程时间戳
	Timestamps bool `json:"timestamps"`
	// Follow 是否持续追踪新输出（仅 WS 流生效；REST 一次性拉取忽略）
	Follow bool `json:"follow"`
}

// LogLine 单行日志（WS 流 line 帧的负载）。
type LogLine struct {
	// Container 来源容器名（编排项目多容器合流时有值）
	Container string `json:"container,omitempty"`
	// Data 日志行内容
	Data string `json:"data"`
}
