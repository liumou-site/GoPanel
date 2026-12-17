// Responses.go 容器管理域的读操作响应体（出参）。
package container

// LogsResult 容器日志响应（REST 一次性拉取）。
type LogsResult struct {
	Logs string `json:"logs"` // 日志
	// Truncated 是否因累计字节上限被截断（true 时内容不含最早部分）
	Truncated bool `json:"truncated"`
}

// ComposeLogsView 编排项目日志聚合响应（REST 一次性拉取）。
type ComposeLogsView struct {
	Logs string `json:"logs"` // 聚合后的日志文本（多容器时每行带 [容器名] 前缀）
	// Truncated 是否因累计字节上限被截断（true 时内容不含最早部分）
	Truncated bool `json:"truncated"`
}

// ComposeDirResponse 编排目录定位响应。
type ComposeDirResponse struct {
	Dir string `json:"dir"` // 宿主机上的编排目录
}

// ContainerNameResponse 容器重命名响应（回显新名）。
type ContainerNameResponse struct {
	Name string `json:"name"`
}

// LXCBindGroupIDResponse 绑定组保存响应（回显 ID）。
type LXCBindGroupIDResponse struct {
	ID uint `json:"id"`
}

// LXCImageIDResponse LXC 镜像操作响应（回显镜像 ID）。
type LXCImageIDResponse struct {
	ID string `json:"id"`
}

// LXCIndexSyncResponse 镜像站索引同步响应。
type LXCIndexSyncResponse struct {
	Mirror    string `json:"mirror"`     // 本次同步的镜像站
	FetchedAt int64  `json:"fetched_at"` // 索引抓取时间（Unix 秒）
	Count     int    `json:"count"`      // 索引条目数
}

// BuilderCreateResponse 创建构建器响应（回显名称）。
type BuilderCreateResponse struct {
	Name string `json:"name"`
}

// BuilderPruneResponse 清理构建器缓存响应（CLI 原始输出）。
type BuilderPruneResponse struct {
	Output string `json:"output"`
}

// BuilderActionResponse 构建器操作响应（回显动作与名称）。
type BuilderActionResponse struct {
	Action string `json:"action"`
	Name   string `json:"name"`
}
