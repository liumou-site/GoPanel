// store_spec_probe.go 应用声明的端口暴露与健康检查（安装向导渲染 + 运行态探测）。
//
// 从 store_spec.go 拆出：那份文件只保留描述结构的主体（StoreAppSpec 及其安装期
// 字段）与解析入口，运行期探测相关的声明独立成文，避免主体继续膨胀。
package service

// StorePort 建议的端口暴露。
// Type 为访问类型：http / https（Web 端口，已安装列表据此拼接跳转 URL）/
// tcp / udp（数据库、DNS 等非 Web 端口，不拼接跳转 URL）；缺省 tcp，
// 协议为 udp 且未声明类型时按 udp 处理。
type StorePort struct {
	Host        string `json:"host"`        // 宿主机端口
	Container   string `json:"container"`   // 容器内端口
	Protocol    string `json:"protocol"`    // 协议（tcp / udp）
	Type        string `json:"type"`        // 访问类型：http / https / tcp / udp
	Description string `json:"description"` // 端口作用说明（安装向导逐行展示）
}

// StoreHealthCheck 单个服务的健康检查声明。安装时注入编排文件对应服务的
// healthcheck 段（服务已自带 healthcheck 时跳过并告警）；compose 运行状态
// 探测会读取容器 Health，配合模板内 depends_on 的 service_healthy 条件即可
// 实现「前端等后端健康后再启动」的多容器依赖编排。
type StoreHealthCheck struct {
	Service     string `json:"service"`      // 服务名（compose services 键）
	Type        string `json:"type"`         // http / cmd
	Port        string `json:"port"`         // http：容器内探测端口（支持 ${VAR} 安装参数）
	Path        string `json:"path"`         // http：探测路径（空 = /health）
	Host        string `json:"host"`         // http：探测地址（空 = 127.0.0.1）
	Command     string `json:"command"`      // cmd：完整探测命令（在容器内执行）
	Interval    int    `json:"interval"`     // 检查间隔秒（0 = 缺省 30）
	Timeout     int    `json:"timeout"`      // 单次超时秒（0 = 缺省 10）
	Retries     int    `json:"retries"`      // 判定不健康所需失败次数（0 = 缺省 3）
	StartPeriod int    `json:"start_period"` // 启动宽限期秒（0 = 不设宽限）
}
