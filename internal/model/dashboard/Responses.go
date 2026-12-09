// Package dashboard 首页仪表盘统计域。
//
// 首页按面板实际业务资源展示统计数据（反向代理、SSL 证书、上游组、
// 后端节点、主机节点、堡垒机主机、DNS 账号、数据库实例、应用数据库、
// 已安装应用、AI 平台资产、全部容器引擎的容器 / 镜像合计），替代旧版的用户数/任务数。
package dashboard

// Summary 首页资源统计（对应 GET /dashboard/summary）。
type Summary struct {
	Proxies             int64 `json:"proxies"`              // 反向代理数量
	Certificates        int64 `json:"certificates"`         // SSL 证书数量
	ExpiredCertificates int64 `json:"expired_certificates"` // 已过期 SSL 证书数量
	Upstreams           int64 `json:"upstreams"`            // 上游组数量
	BackendNodes        int64 `json:"backend_nodes"`        // 后端节点数量（upstream_node）
	// BackendNodesOnline / Offline 后端节点在线 / 离线数（unknown 计入离线）
	BackendNodesOnline  int64 `json:"backend_nodes_online"`
	BackendNodesOffline int64 `json:"backend_nodes_offline"`
	HostNodes           int64 `json:"host_nodes"` // 主机节点数量
	// HostNodesOnline / Offline 主机节点在线 / 离线数（unknown 计入离线）
	HostNodesOnline  int64 `json:"host_nodes_online"`
	HostNodesOffline int64 `json:"host_nodes_offline"`
	// HostNodeApplies 待审批的接入申请数（子节点主动申请，等她/他点同意）
	HostNodeApplies int64 `json:"host_node_applies"`
	SSHHosts        int64 `json:"ssh_hosts"`    // 堡垒机主机数量
	DNSAccounts     int64 `json:"dns_accounts"` // DNS 账号数量
	// DNSAccountsOK / Fail 连接检测正常 / 失败数（unknown=未检测不计入）
	DNSAccountsOK   int64 `json:"dns_accounts_ok"`
	DNSAccountsFail int64 `json:"dns_accounts_fail"`
	Databases       int64 `json:"databases"`      // 数据库实例数量（db_database）
	AppDatabases    int64 `json:"app_databases"`  // 应用数据库数量（纳管实例内的库记录合计）
	InstalledApps   int64 `json:"installed_apps"` // 已安装应用数量

	// AI 平台资产（首页「AI 平台」「AI 平台账户」两张卡片）。
	// 健康口径与 AI 账户页一致：ok=正常、failed=异常；未检测 = 总数 - ok - failed。
	AIPlatforms    int64 `json:"ai_platforms"`     // AI 平台（服务商）数量（ai_platform）
	AIAccounts     int64 `json:"ai_accounts"`      // AI 平台账户数量（ai_account）
	AIAccountsOK   int64 `json:"ai_accounts_ok"`   // 连接检测正常的账户数（health_status=ok）
	AIAccountsFail int64 `json:"ai_accounts_fail"` // 连接检测异常的账户数（health_status=failed）

	// 容器资源（全部引擎合计；全部引擎不可达时 Available=false，数值保持 0）
	ContainerEngines   int64 `json:"container_engines"`    // 纳管的容器引擎数量
	ContainerEnginesUp int64 `json:"container_engines_up"` // 采集成功的引擎数量
	DockerAvailable    bool  `json:"docker_available"`     // 是否至少有一个引擎可用
	DockerContainers   int64 `json:"docker_containers"`    // 全部引擎容器总数
	DockerRunning      int64 `json:"docker_running"`       // 全部引擎运行中容器数
	DockerImages       int64 `json:"docker_images"`        // 全部引擎镜像数量

	// 体检总分（首页体检卡片）：本机 + 全部在线受管节点的横向总览。
	// 采集失败 / 非 Linux 时 available=false 且分值 0，不给好看的数字。
	Check CheckSummary `json:"check"`
}

// CheckSummary 首页体检卡片数据（体检分值体系的横向总览）。
//
// 语义与 systemcheck.Score 对齐：Score 是**平均分**，Grade 取**最低分节点**的
// 等级（木桶口径）——一台机器开不了机，不该被其余机器的满分抬成「优秀」。
type CheckSummary struct {
	Available bool   `json:"available"` // 是否采到至少一台（采不到时为 false，Score 无意义）
	Score     int    `json:"score"`     // 平均分 0~100
	Grade     string `json:"grade"`     // 总览等级：excellent / good / pass / fail / unknown
	MinScore  int    `json:"min_score"` // 最低分节点的分值
	MinName   string `json:"min_name"`  // 最低分节点名（单机部署时即本机主机名）
	Nodes     int    `json:"nodes"`     // 参与体检的节点数（含本机）
	Failed    int    `json:"failed"`    // 采集失败的节点数（离线 / 不可达）
	Error     int    `json:"error"`     // 所有节点「必须处理」条数合计
	Warning   int    `json:"warning"`   // 所有节点「建议处理」条数合计
	// CollectedAt 本次体检完成时间（Unix 秒，0=从未体检过）。
	// 首页展示的是上一次结果，卡片据此提示「体检完成时间」，避免被误读成实时值。
	CollectedAt int64 `json:"collected_at"`
}
