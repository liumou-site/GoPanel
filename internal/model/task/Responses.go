// Responses.go 任务域响应模型（出参，强类型收口 gin.H）。
package task

// TaskStartResponse 创建后台任务类接口的统一出参：
// 接口只创建任务并立即返回任务 ID，执行过程在任务中心跟踪。
type TaskStartResponse struct {
	// TaskID 后台任务 ID
	TaskID string `json:"task_id"`
}

// TaskNameStartResponse 创建任务并回显资源名（编排更新 / 容器创建等）。
type TaskNameStartResponse struct {
	// Name 任务关联的资源名（编排名 / 容器名）
	Name string `json:"name"`
	// TaskID 后台任务 ID
	TaskID string `json:"task_id"`
}

// TaskFileStartResponse 创建任务并回显上传文件名（容器镜像导入）。
type TaskFileStartResponse struct {
	// TaskID 后台任务 ID
	TaskID string `json:"task_id"`
	// File 上传的源文件名
	File string `json:"file"`
}

// TaskScopeStartResponse 创建任务并回显作用范围（资产包构建 / 导入）。
type TaskScopeStartResponse struct {
	// TaskID 后台任务 ID
	TaskID string `json:"task_id"`
	// Scope 任务作用范围
	Scope string `json:"scope"`
}

// TaskMessageStartResponse 创建任务并附创建结果说明。
type TaskMessageStartResponse struct {
	// TaskID 后台任务 ID
	TaskID string `json:"task_id"`
	// Message 创建结果说明
	Message string `json:"message"`
}

// RunningTaskCountResponse 运行中任务数响应。
type RunningTaskCountResponse struct {
	// Count 当前运行中的任务数
	Count int64 `json:"count"`
}

// DownloadTicketResponse 任务产物下载票据响应。
type DownloadTicketResponse struct {
	// Ticket 短时效下载票据
	Ticket string `json:"ticket"`
	// ExpiresAt 票据过期时间（Unix 秒）
	ExpiresAt int64 `json:"expires_at"`
}
