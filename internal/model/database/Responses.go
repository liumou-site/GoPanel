// Responses.go 数据库管理域的读操作响应体（出参）。
package database

import (
	"time"

	"cnb.cool/liumou178/GoPanel/internal/model/servicemgr"
)

// DatabaseView 数据库实例视图（密码不回传明文）。
type DatabaseView struct {
	Id          uint   `json:"id"`           // 主键ID
	Uuid        string `json:"uuid"`         // 全局标识
	Name        string `json:"name"`         // 实例名称
	Type        string `json:"type"`         // 数据库类型
	From        string `json:"from"`         // 来源（local=本机容器 host=宿主机安装 remote=远程）
	Version     string `json:"version"`      // 版本
	Address     string `json:"address"`      // 地址
	Engine      string `json:"engine"`       // 容器所属引擎（local 来源）
	EngineOwner string `json:"engine_owner"` // 容器引擎所属宿主用户（local 来源）
	Port        uint   `json:"port"`         // 端口
	InitialDB   string `json:"initial_db"`   // 初始库
	Username    string `json:"username"`     // 管理账号
	HasPassword bool   `json:"has_password"` // 是否已配置密码
	ServiceUnit string `json:"service_unit"` // 绑定的宿主机 systemd unit（host 来源）
	SSL         bool   `json:"ssl"`          // 启用 TLS
	SkipVerify  bool   `json:"skip_verify"`  // 跳过证书校验
	Timeout     uint   `json:"timeout"`      // 连接超时（秒）
	Description string `json:"description"`  // 描述
	Created     uint   `json:"created"`      // 创建时间（Unix 秒）
	Updated     uint   `json:"updated"`      // 更新时间（Unix 秒）
}

// DatabaseOption 数据库实例下拉选项（库/账号管理页选择实例）。
type DatabaseOption struct {
	Uuid     string `json:"uuid"`     // 全局标识
	Type     string `json:"type"`     // 数据库类型
	From     string `json:"from"`     // 来源
	Name     string `json:"name"`     // 实例名称
	Address  string `json:"address"`  // 地址
	Engine   string `json:"engine"`   // 容器所属引擎（local 来源）
	Port     uint   `json:"port"`     // 端口
	Version  string `json:"version"`  // 版本
	Username string `json:"username"` // 管理账号
}

// MysqlDBView MySQL 数据库记录视图。
type MysqlDBView struct {
	Id           uint      `json:"id"`            // 主键ID
	Uuid         string    `json:"uuid"`          // 全局标识
	CreatedAt    time.Time `json:"created_at"`    // 创建时间
	Name         string    `json:"name"`          // 库名
	From         string    `json:"from"`          // 来源
	InstanceUuid string    `json:"instance_uuid"` // 所属实例UUID
	Format       string    `json:"format"`        // 字符集
	Collation    string    `json:"collation"`     // 排序规则
	UserUuid     string    `json:"user_uuid"`     // 绑定账号UUID
	Permission   string    `json:"permission"`    // 可访问主机
	IsDelete     bool      `json:"is_delete"`     // 已删除标记
	Description  string    `json:"description"`   // 描述
	Created      uint      `json:"created"`       // 创建时间戳
}

// MysqlUserView MySQL 账号视图。
type MysqlUserView struct {
	Uuid        string `json:"uuid"`        // 全局标识
	Username    string `json:"username"`    // 用户名
	Host        string `json:"host"`        // 主机
	Password    string `json:"password"`    // 密码（仅新建/改密回显，列表为空）
	Description string `json:"description"` // 描述
	IsDelete    bool   `json:"is_delete"`   // 已删除标记
}

// MysqlGrantView MySQL 授权视图。
type MysqlGrantView struct {
	DBName   string `json:"db_name"`   // 被授权库名
	UserUuid string `json:"user_uuid"` // 被授权账号UUID
}

// MysqlGrantSummary 按库聚合的授权账号列表。
type MysqlGrantSummary struct {
	DbName string   `json:"db_name"` // 库名
	Users  []string `json:"users"`   // 已授权账号UUID列表
}

// FormatCollation 字符集/排序规则选项。
type FormatCollation struct {
	Format     string   `json:"format"`     // 字符集
	Collations []string `json:"collations"` // 排序规则列表
}

// MysqlStatus MySQL 运行状态（SHOW GLOBAL STATUS 关键指标）。
type MysqlStatus struct {
	Uptime            string `json:"uptime"`                           // 运行时长（秒）
	ThreadsConnected  string `json:"threads_connected"`                // 当前连接数
	MaxUsedConns      string `json:"max_used_connections"`             // 历史最大连接数
	Questions         string `json:"questions"`                        // 累计请求数
	BytesReceived     string `json:"bytes_received"`                   // 累计接收字节
	BytesSent         string `json:"bytes_sent"`                       // 累计发送字节
	SlowQueries       string `json:"slow_queries"`                     // 慢查询数
	InnodbBufferReads string `json:"innodb_buffer_pool_reads"`         // InnoDB 缓冲池读取次数
	InnodbBufferHits  string `json:"innodb_buffer_pool_read_requests"` // InnoDB 缓冲池命中请求
}

// MysqlVariables MySQL 运行参数视图。
type MysqlVariables struct {
	MaxConnections   string `json:"max_connections"`         // 最大连接数
	InnodbBufferPool string `json:"innodb_buffer_pool_size"` // InnoDB 缓冲池大小
	SlowQueryLog     string `json:"slow_query_log"`          // 慢查询日志开关
	LongQueryTime    string `json:"long_query_time"`         // 慢查询阈值（秒）
	WaitTimeout      string `json:"wait_timeout"`            // 连接空闲超时
	SortBufferSize   string `json:"sort_buffer_size"`        // 排序缓冲区
	JoinBufferSize   string `json:"join_buffer_size"`        // 连接缓冲区
	ReadBufferSize   string `json:"read_buffer_size"`        // 读缓冲区
	ThreadCacheSize  string `json:"thread_cache_size"`       // 线程缓存
	TmpTableSize     string `json:"tmp_table_size"`          // 临时表大小
	KeyBufferSize    string `json:"key_buffer_size"`         // 我的ISAM 键缓冲区
}

// PostgresqlDBView PostgreSQL 数据库记录视图。
type PostgresqlDBView struct {
	Id           uint      `json:"id"`            // 主键ID
	Uuid         string    `json:"uuid"`          // 全局标识
	CreatedAt    time.Time `json:"created_at"`    // 创建时间
	Name         string    `json:"name"`          // 库名
	From         string    `json:"from"`          // 来源
	InstanceUuid string    `json:"instance_uuid"` // 所属实例UUID
	Format       string    `json:"format"`        // 编码
	UserUuid     string    `json:"user_uuid"`     // 绑定账号UUID
	SuperUser    bool      `json:"super_user"`    // 是否超级用户
	IsDelete     bool      `json:"is_delete"`     // 已删除标记
	Description  string    `json:"description"`   // 描述
	Created      uint      `json:"created"`       // 创建时间戳
}

// PostgresqlUserView PostgreSQL 账号视图。
type PostgresqlUserView struct {
	Uuid        string `json:"uuid"`        // 全局标识
	Username    string `json:"username"`    // 用户名
	SuperUser   bool   `json:"super_user"`  // 是否超级用户
	Description string `json:"description"` // 描述
}

// RedisConfView Redis 配置视图。
type RedisConfView struct {
	Name          string `json:"name"`           // 实例名称
	Port          int64  `json:"port"`           // 端口
	ContainerName string `json:"container_name"` // 容器名（local 模式）
	Timeout       string `json:"timeout"`        // 连接超时
	Maxclients    string `json:"maxclients"`     // 最大客户端
	Requirepass   string `json:"requirepass"`    // 密码开关（yes/no）
	Maxmemory     string `json:"maxmemory"`      // 最大内存
}

// RedisStatusView Redis 运行状态。
type RedisStatusView struct {
	TcpPort                  string `json:"tcp_port"`                   // 端口
	UptimeInDays             string `json:"uptime_in_days"`             // 运行天数
	ConnectedClients         string `json:"connected_clients"`          // 当前客户端连接数
	UsedMemory               string `json:"used_memory"`                // 已用内存（字节）
	UsedMemoryRss            string `json:"used_memory_rss"`            // RSS 内存
	UsedMemoryPeak           string `json:"used_memory_peak"`           // 历史峰值内存
	MemFragmentationRatio    string `json:"mem_fragmentation_ratio"`    // 内存碎片率
	TotalConnectionsReceived string `json:"total_connections_received"` // 累计接收连接
	TotalCommandsProcessed   string `json:"total_commands_processed"`   // 累计处理命令
	InstantaneousOpsPerSec   string `json:"instantaneous_ops_per_sec"`  // 每秒操作数
	KeyspaceHits             string `json:"keyspace_hits"`              // 键命中
	KeyspaceMisses           string `json:"keyspace_misses"`            // 键未命中
}

// RedisPersistenceView Redis 持久化配置视图。
type RedisPersistenceView struct {
	Appendonly  string `json:"appendonly"`  // 是否开启 AOF
	Appendfsync string `json:"appendfsync"` // AOF 同步策略
	Save        string `json:"save"`        // RDB 快照规则
}

// MongodbDBView MongoDB 数据库记录视图。
type MongodbDBView struct {
	Id           uint      `json:"id"`            // 主键ID
	Uuid         string    `json:"uuid"`          // 全局标识
	CreatedAt    time.Time `json:"created_at"`    // 创建时间
	Name         string    `json:"name"`          // 库名
	From         string    `json:"from"`          // 来源
	InstanceUuid string    `json:"instance_uuid"` // 所属实例UUID
	UserUuid     string    `json:"user_uuid"`     // 绑定账号UUID
	IsDelete     bool      `json:"is_delete"`     // 已删除标记
	Description  string    `json:"description"`   // 描述
	Created      uint      `json:"created"`       // 创建时间戳
}

// MongodbPrivilegesView MongoDB 账号权限视图。
type MongodbPrivilegesView struct {
	Uuid       string `json:"uuid"`       // 全局标识
	Username   string `json:"username"`   // 用户名
	Permission string `json:"permission"` // 权限
}

// BackupFileView 备份文件视图。
type BackupFileView struct {
	FileName  string `json:"file_name"`  // 文件名
	FileDir   string `json:"file_dir"`   // 目录
	CreatedAt string `json:"created_at"` // 创建时间
	Size      int64  `json:"size"`       // 大小（字节）
}

// ContainerInfo 本机容器探测结果。
type ContainerInfo struct {
	ContainerID    string `json:"container_id"`    // 容器 ID（跨引擎同名时用于精确选择）
	ContainerName  string `json:"container_name"`  // 容器名
	Engine         string `json:"engine"`          // 容器所属引擎（docker/kiri/podman/nerdctl/lxc）
	EngineOwner    string `json:"engine_owner"`    // 容器引擎所属宿主用户
	EngineEndpoint string `json:"engine_endpoint"` // 容器引擎端点（内部路由用）
	Image          string `json:"image"`           // 镜像名
	Port           uint   `json:"port"`            // 对外端口
	State          string `json:"state"`           // 运行状态
	// 从容器详情（环境变量 / 启动参数 / 1Panel .env）解析出的管理凭据，
	// 选中容器自动填充纳管表单；无值为空
	Username  string `json:"username"`
	Password  string `json:"password"`
	InitialDB string `json:"initial_db"`
}

// HostServiceView 宿主机数据库服务探测结果（纳管入口数据）。
type HostServiceView struct {
	Service      string             `json:"service"`       // 服务清单名（mysql/mariadb/postgresql/redis/valkey/mongodb）
	DBType       string             `json:"db_type"`       // 建议的数据库类型（valkey 归入 redis）
	Installed    bool               `json:"installed"`     // 本机是否已安装
	Running      bool               `json:"running"`       // 是否运行中
	RunMode      servicemgr.RunMode `json:"run_mode"`      // native=宿主机 systemd / docker=容器
	Unit         string             `json:"unit"`          // systemd unit 名（native 模式）
	Version      string             `json:"version"`       // 检测到的版本
	Port         int                `json:"port"`          // 建议端口（清单候选值）
	Listening    bool               `json:"listening"`     // 端口是否在本机监听
	Adopted      bool               `json:"adopted"`       // 是否已纳管（存在对应实例）
	InstanceUuid string             `json:"instance_uuid"` // 已纳管的实例 UUID（未纳管为空）
}

// HostServiceActionView 宿主机服务操作结果。
type HostServiceActionView struct {
	Unit   string `json:"unit"`   // systemd unit 名
	Action string `json:"action"` // 执行的操作
}

// DBTerminalTicket 实例终端票据（Web 终端首次连接用）。
type DBTerminalTicket struct {
	Ticket    string `json:"ticket"`     // 一次性连接票据（60 秒有效）
	Uuid      string `json:"uuid"`       // 实例 UUID
	Name      string `json:"name"`       // 实例名称
	Type      string `json:"type"`       // 数据库类型
	Cli       string `json:"cli"`        // 自动登录所用的命令行客户端（空=仅进入实例 Shell）
	ExpiresAt int64  `json:"expires_at"` // 票据过期时间（Unix 秒级时间戳）
	SessionID string `json:"session_id"` // 本次连接所属会话（重连时回传此值附着到同一 PTY）
}

// DBTerminalProbe 实例终端可用性探测结果。
type DBTerminalProbe struct {
	Available bool   `json:"available"` // 是否可在面板内直接打开终端
	Cli       string `json:"cli"`       // 可用的命令行客户端（mysql/psql/redis-cli/mongosh…，探测不到为空）
	Message   string `json:"message"`   // 不可用原因（可用时为空）
}

// MonitorMetric 单条监控指标（值由后端按类型格式化为可读文本）。
type MonitorMetric struct {
	Key   string `json:"key"`   // 指标键（同类型实例间稳定，便于前端对比）
	Label string `json:"label"` // 指标名称
	Value string `json:"value"` // 指标值（已格式化，未知为 "-"）
	Unit  string `json:"unit"`  // 单位（百分比为 "%"，无单位为空）
}

// MonitorGroup 监控指标分组（各数据库类型的分组与指标不同）。
type MonitorGroup struct {
	Title   string          `json:"title"`   // 分组标题（如「概览」「事务与缓存」）
	Metrics []MonitorMetric `json:"metrics"` // 分组内指标
}

// DatabaseMonitorView 单实例监控视图。
//
// 监控以实例为最小单位：同一条记录同时覆盖本机容器 / 宿主机安装 / 远程连接，
// 前端无需区分实例来源，只需按 Type 渲染该类型的指标组。
type DatabaseMonitorView struct {
	Uuid        string         `json:"uuid"`         // 实例 UUID
	Name        string         `json:"name"`         // 实例名称
	Type        string         `json:"type"`         // 数据库类型（原始取值，如 mariadb/valkey）
	Kind        string         `json:"kind"`         // 归一化类型（mysql/postgresql/redis/mongodb）
	Engine      string         `json:"engine"`       // 容器所属引擎（local 来源）
	EngineOwner string         `json:"engine_owner"` // 容器引擎所属宿主用户（local 来源）
	Target      string         `json:"target"`       // 连接目标（地址:端口，或容器名 / socket 路径）
	Version     string         `json:"version"`      // 版本（实例记录值；采集到实际版本时以实际值为准）
	Online      bool           `json:"online"`       // 本次采集是否成功
	Message     string         `json:"message"`      // 采集失败原因（成功时为空）
	LatencyMs   int64          `json:"latency_ms"`   // 采集耗时（毫秒，含建连）
	CollectedAt int64          `json:"collected_at"` // 采集时间（Unix 秒）
	Groups      []MonitorGroup `json:"groups"`       // 该类型的指标分组（离线为空）
}
