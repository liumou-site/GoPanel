/** 数据库管理域类型 — 响应（与后端 internal/model/database/Responses.go 对齐） */

/** 数据库类型 */
export type DatabaseType =
  "mysql" | "mariadb" | "postgresql" | "redis" | "valkey" | "mongodb";

/** 实例来源：local=本机容器 host=宿主机安装 remote=远程 */
export type DatabaseFrom = "local" | "host" | "remote";

/** 数据库实例视图（密码不回传） */
export interface DatabaseView {
  /** 下行数据：实例 ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：数据库类型 */
  type: DatabaseType;
  /** 下行数据：来源（local / host / remote） */
  from: DatabaseFrom;
  /** 下行数据：版本 */
  version: string;
  /** 下行数据：连接地址 */
  address: string;
  /** 下行数据：容器所属引擎（local 来源；docker/kiri/podman/nerdctl/lxc） */
  engine?: string;
  /** 下行数据：容器引擎所属宿主用户（local 来源） */
  engine_owner?: string;
  /** 下行数据：连接端口 */
  port: number;
  /** 下行数据：初始数据库名 */
  initial_db: string;
  /** 下行数据：连接用户名 */
  username: string;
  /** 下行数据：是否已设置密码 */
  has_password: boolean;
  /** 下行数据：绑定的宿主机 systemd unit（host 来源） */
  service_unit: string;
  /** 下行数据：是否启用 SSL */
  ssl: boolean;
  /** 下行数据：是否跳过证书校验 */
  skip_verify: boolean;
  /** 下行数据：连接超时（秒） */
  timeout: number;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
}

/** 实例下拉选项 */
export interface DatabaseOption {
  /** 下行数据：实例 ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：数据库类型 */
  type: DatabaseType;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：连接地址 */
  address: string;
  /** 下行数据：容器所属引擎（local 来源） */
  engine?: string;
  /** 下行数据：连接端口 */
  port: number;
  /** 下行数据：版本 */
  version: string;
  /** 下行数据：连接用户名 */
  username: string;
}

/** 本机容器探测结果 */
export interface ContainerInfo {
  /** 下行数据：容器 ID（跨引擎同名时用于精确选择） */
  container_id: string;
  /** 下行数据：容器名 */
  container_name: string;
  /** 下行数据：容器所属引擎（docker/kiri/podman/nerdctl/lxc） */
  engine: string;
  /** 下行数据：容器引擎所属宿主用户 */
  engine_owner: string;
  /** 下行数据：容器引擎端点（内部路由用） */
  engine_endpoint: string;
  /** 下行数据：镜像名 */
  image: string;
  /** 下行数据：映射端口 */
  port: number;
  /** 下行数据：容器状态 */
  state: string;
  /** 下行数据：从容器详情解析的管理账号 */
  username?: string;
  /** 下行数据：从容器详情解析的管理密码 */
  password?: string;
  /** 下行数据：初始/默认库 */
  initial_db?: string;
}

/** 宿主机数据库服务探测结果（纳管入口数据） */
export interface HostServiceView {
  /** 下行数据：服务清单名（mysql/mariadb/postgresql/redis/valkey/mongodb） */
  service: string;
  /** 下行数据：建议的数据库类型（valkey 归入 redis） */
  db_type: DatabaseType;
  /** 下行数据：本机是否已安装 */
  installed: boolean;
  /** 下行数据：是否运行中 */
  running: boolean;
  /** 下行数据：运行形态 native=宿主机 / docker=容器 */
  run_mode: string;
  /** 下行数据：systemd unit 名（native）或容器名（docker） */
  unit: string;
  /** 下行数据：检测到的版本 */
  version: string;
  /** 下行数据：建议端口 */
  port: number;
  /** 下行数据：端口是否在本机监听 */
  listening: boolean;
  /** 下行数据：是否已纳管 */
  adopted: boolean;
  /** 下行数据：已纳管的实例 UUID（未纳管为空串） */
  instance_uuid: string;
}

/** 宿主机服务纳管请求 */
export interface HostAdopt {
  /** 服务清单名 */
  service: string;
  /** 实例名称（空=服务名） */
  name?: string;
  /** 端口（空=自动） */
  port?: number;
  /** 管理账号 */
  username?: string;
  /** 管理密码 */
  password?: string;
  /** 初始库（PG） */
  initial_db?: string;
  /** 描述 */
  description?: string;
}

/** 备份文件视图 */
export interface BackupFileView {
  /** 下行数据：备份文件名 */
  file_name: string;
  /** 下行数据：所在目录 */
  file_dir: string;
  /** 下行数据：创建时间 */
  created_at: string;
  /** 下行数据：文件大小（字节） */
  size: number;
}

/** 实例终端票据（Web 终端首次连接用） */
export interface DBTerminalTicket {
  /** 下行数据：一次性连接票据（60 秒有效） */
  ticket: string;
  /** 下行数据：实例 UUID */
  uuid: string;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：数据库类型 */
  type: DatabaseType;
  /** 下行数据：自动登录使用的客户端（空=仅进入实例 Shell） */
  cli: string;
  /** 下行数据：过期时间（Unix 秒） */
  expires_at: number;
  /** 下行数据：本次连接所属会话（重连时回传以附着同一 PTY） */
  session_id: string;
}

/** 在线终端会话（节点本地注册，不含任何凭据） */
export interface DBTerminalSessionView {
  /** 下行数据：会话唯一编号 */
  session_id: string;
  /** 下行数据：所属实例 UUID */
  instance_uuid: string;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：归一化数据库类型 */
  type: DatabaseType;
  /** 下行数据：实例来源 */
  from: DatabaseFrom;
  /** 下行数据：自动登录客户端 */
  cli: string;
  /** 下行数据：建立时间（Unix 秒） */
  started_at: number;
  /** 下行数据：最近活动时间（Unix 秒） */
  last_seen: number;
  /** 下行数据：当前是否有浏览器连接 */
  attached: boolean;
}

/** 终端快捷命令（内置预设 builtin=true，不可编辑/删除） */
export interface DBQuickCommandView {
  /** 下行数据：命令 UUID（内置为 builtin- 前缀） */
  uuid: string;
  /** 下行数据：显示名称 */
  name: string;
  /** 下行数据：注入终端的命令文本 */
  command: string;
  /** 下行数据：适用的数据库类型 */
  db_type: string;
  /** 下行数据：排序值 */
  sort: number;
  /** 下行数据：是否内置只读预设 */
  builtin: boolean;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

/** 实例终端可用性探测结果 */
export interface DBTerminalProbe {
  /** 下行数据：是否可打开终端 */
  available: boolean;
  /** 下行数据：将使用的客户端（探测不到为空） */
  cli: string;
  /** 下行数据：不可用/降级原因（可用时为空） */
  message: string;
}

/** 分页响应 data（request 解包后，对齐 AuthorizationManagement 分页口径） */
export interface PagedData<T> {
  /** 下行数据：当前页数据 */
  items: T[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：页码 */
  page: number;
  /** 下行数据：页大小 */
  page_size: number;
  /** 下行数据：总页数 */
  total_pages: number;
}

/** 单条监控指标（值已由后端按类型格式化） */
export interface MonitorMetric {
  /** 下行数据：指标键（同类型实例间稳定，便于对比） */
  key: string;
  /** 下行数据：指标名称 */
  label: string;
  /** 下行数据：指标值（未知为 "-"） */
  value: string;
  /** 下行数据：单位（百分比为 "%"，无单位为空串） */
  unit: string;
}

/** 监控指标分组（分组与指标随数据库类型变化） */
export interface MonitorGroup {
  /** 下行数据：分组标题（概览 / 吞吐与流量 / InnoDB 缓存…） */
  title: string;
  /** 下行数据：分组内指标 */
  metrics: MonitorMetric[];
}

/** 单实例监控视图（一条记录对应一个实例，不区分实例来源） */
export interface DatabaseMonitor {
  /** 下行数据：实例 UUID */
  uuid: string;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：数据库类型（原始取值，如 mariadb / valkey） */
  type: DatabaseType;
  /** 下行数据：归一化类型（mysql / postgresql / redis / mongodb） */
  kind: "mysql" | "postgresql" | "redis" | "mongodb";
  /** 下行数据：容器所属引擎（local 来源） */
  engine?: string;
  /** 下行数据：容器引擎所属宿主用户（local 来源） */
  engine_owner?: string;
  /** 下行数据：连接目标（地址:端口，或容器名 / socket 路径） */
  target: string;
  /** 下行数据：版本（优先为实际采集值） */
  version: string;
  /** 下行数据：本次采集是否成功 */
  online: boolean;
  /** 下行数据：采集失败原因（成功时为空串） */
  message: string;
  /** 下行数据：采集耗时（毫秒） */
  latency_ms: number;
  /** 下行数据：采集时间（Unix 秒） */
  collected_at: number;
  /** 下行数据：该类型的指标分组（离线为空数组） */
  groups: MonitorGroup[];
  /** 综合视图：实例所属节点 UUID（主节点为空串；单节点视图不返回） */
  node_uuid?: string;
  /** 综合视图：实例所属节点名称（主节点为「主节点」） */
  node_name?: string;
}
