// compose_requests.go 编排相关请求体（从 compose_handlers.go 拆出，控制单文件行数）。
package container

// ComposeSaveRequest 保存编排文件请求。
type ComposeSaveRequest struct {
	Name     string `json:"name"`     // 编排项目名（唯一标识）
	Endpoint string `json:"endpoint"` // 项目所属引擎端点（多引擎聚合时必传）
	Content  string `json:"content"`  // compose YAML 文件完整内容
	// Force 强制拉取新镜像并重建容器：创建任务中心后台任务（逐镜像拉取 +
	// docker compose up -d --force-recreate），立即返回 task_id 供前端
	// 弹窗与任务中心轮询实时进度。
	Force bool `json:"force"`
}

// ComposeEnvSaveRequest 保存编排项目 .env 环境变量请求。
type ComposeEnvSaveRequest struct {
	Name     string `json:"name"`     // 编排项目名
	Endpoint string `json:"endpoint"` // 项目所属引擎端点（多引擎聚合时必传）
	Content  string `json:"content"`  // .env 文件文本内容（KEY=VALUE 格式，# 注释保留）
}

// ComposeCreateRequest 创建自定义编排请求。
type ComposeCreateRequest struct {
	Name      string            `json:"name"`      // 编排项目名（小写字母数字开头，即目录名）
	Endpoint  string            `json:"endpoint"`  // 目标引擎端点（留空=默认引擎）
	Engine    string            `json:"engine"`    // 目标引擎类型（只给类型时必须能唯一确定端点）
	Content   string            `json:"content"`   // compose YAML 文件完整内容
	Variables map[string]string `json:"variables"` // 编排变量（写入项目目录 .env）
}
