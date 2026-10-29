/** 网卡地址 */
export interface NICAddress {
  /** 下行数据：网卡名 */
  nic: string;
  /** 下行数据：网卡 IP 地址 */
  address: string;
}

/** 宿主机运行环境信息 */
export interface HostEnvironment {
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：操作系统家族 */
  os_family: string;
  /** 下行数据：内核版本 */
  kernel: string;
  /** 下行数据：架构 */
  arch: string;
  /** 下行数据：CPU 型号 */
  cpu_model: string;
  /** 下行数据：CPU 核数 */
  cpu_cores: number;
  /** 下行数据：主机名 */
  hostname: string;
  /** 下行数据：默认出口 IP */
  default_ip: string;
  /** 下行数据：默认出口网卡 */
  default_nic: string;
  /** 下行数据：本机网卡地址列表 */
  local_ips: NICAddress[];
  /** 下行数据：开机时间（Unix 秒） */
  boot_time: number;
  /** 下行数据：系统运行时长（秒） */
  uptime: number;
  /** 下行数据：面板进程启动时间（Unix 秒） */
  start_time: number;
  /** 下行数据：面板进程运行时长（秒） */
  proc_uptime: number;
  /** 下行数据：Go 版本 */
  go_version: string;
}

/** 百分比指标（后端保证 0-100，available=false 表示不可用） */
export interface PercentMetric {
  /** 下行数据：百分比值（0-100） */
  percent: number;
  /** 下行数据：指标是否可用 */
  available: boolean;
}

/** 容量型指标（字节） */
export interface UsageMetric {
  /** 下行数据：总量（字节） */
  total: number;
  /** 下行数据：已用（字节） */
  used: number;
  /** 下行数据：空闲（字节） */
  free: number;
  /** 下行数据：使用率（0-100） */
  percent: number;
  /** 下行数据：指标是否可用 */
  available: boolean;
}

/** 磁盘（挂载点）使用情况 */
export interface DiskUsage extends UsageMetric {
  /** 下行数据：设备名 */
  device: string;
  /** 下行数据：挂载点 */
  mount: string;
  /** 下行数据：文件系统类型 */
  fstype: string;
}

/** 实时性能指标 */
export interface HostMetrics {
  /** 下行数据：1 分钟负载 */
  load1: number;
  /** 下行数据：5 分钟负载 */
  load5: number;
  /** 下行数据：15 分钟负载 */
  load15: number;
  /** 下行数据：1 分钟负载占比（%） */
  load1_pct: number;
  /** 下行数据：5 分钟负载占比（%） */
  load5_pct: number;
  /** 下行数据：15 分钟负载占比（%） */
  load15_pct: number;
  /** 下行数据：CPU 使用率 */
  cpu: PercentMetric;
  /** 下行数据：内存使用 */
  memory: UsageMetric;
  /** 下行数据：swap 使用 */
  swap: UsageMetric;
  /** 下行数据：各挂载点磁盘使用 */
  disks: DiskUsage[];
  /** 下行数据：磁盘总量 */
  disk_total: UsageMetric;
  /** 下行数据：累计接收字节（开机以来） */
  net_received: number;
  /** 下行数据：累计发送字节（开机以来） */
  net_sent: number;
  /** 下行数据：实时下载速率（字节/秒，首帧基线不足时为 0） */
  net_down: number;
  /** 下行数据：实时上传速率（字节/秒，首帧基线不足时为 0） */
  net_up: number;
  /** 下行数据：进程数 */
  processes: number;
  /** 下行数据：温度（CPU / 磁盘 / 内存，硬件不支持时 available=false） */
  temps: TempsMetric;
  /** 下行数据：采集时间（Unix 毫秒） */
  collected_at: number;
  /** 下行数据：采集告警列表 */
  warnings: string[];
}

/** 环境信息 + 实时指标 */
export interface HostOverview {
  /** 下行数据：宿主机环境 */
  environment: HostEnvironment;
  /** 下行数据：实时性能指标 */
  metrics: HostMetrics;
}

/** 端口协议标识 */
export type PortProtocol = "tcp" | "tcp6" | "udp" | "udp6";

/** 监听端口关联的进程 */
export interface PortProcess {
  /** 下行数据：进程PID */
  pid: number;
  /** 下行数据：进程名 */
  name: string;
  /** 进程可执行文件路径（权限不足时可能为空） */
  path: string;
  /** 完整命令行 */
  command: string;
}

/** 一条监听端口记录（端口号 + 协议 + 监听地址 + 关联进程） */
export interface PortRecord {
  /** 下行数据：协议 */
  protocol: PortProtocol | string;
  /** 监听地址（0.0.0.0 表示全部网卡，:: 表示全部 IPv6 地址） */
  address: string;
  /** 下行数据：端口号 */
  port: number;
  /** 地址族：ipv4 / ipv6 */
  family: string;
  /** 下行数据：关联进程列表 */
  processes: PortProcess[];
}

/** 端口汇总统计 */
export interface PortStats {
  /** 下行数据：tcp 端口数 */
  tcp: number;
  /** 下行数据：udp 端口数 */
  udp: number;
  /** 下行数据：IPv4 端口数 */
  ipv4: number;
  /** 下行数据：IPv6 端口数 */
  ipv6: number;
  /** 已关联到进程的监听项数量 */
  known: number;
  /** 未关联到进程的监听项数量 */
  unknown: number;
  /** 采集时间（Unix 毫秒） */
  collected_at: number;
}

/** 监听端口列表（含协议分布与统计） */
export interface PortOverview {
  /** 下行数据：端口记录列表 */
  list: PortRecord[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：各协议计数 */
  protocols: Record<string, number>;
  /** 下行数据：汇总统计 */
  stats: PortStats;
}

/** 单个温度传感器读数 */
export interface TempSensorMetric {
  /** 下行数据：传感器名称（如 Tctl / nvme0 Composite） */
  label: string;
  /** 下行数据：摄氏度 */
  celsius: number;
}

/** 单块磁盘温度 */
export interface DiskTempMetric {
  /** 下行数据：设备名（nvme0 / sda） */
  device: string;
  /** 下行数据：摄氏度 */
  celsius: number;
  /** 下行数据：数据来源 hwmon / smartctl */
  source: string;
}

/** 温度采集结果（硬件不支持时 available=false，前端隐藏温度卡片） */
export interface TempsMetric {
  /** 下行数据：CPU 温度（未采集到为 null） */
  cpu: TempSensorMetric | null;
  /** 下行数据：内存（DIMM）温度，普通机器通常为空 */
  memory: TempSensorMetric[] | null;
  /** 下行数据：磁盘温度（按设备） */
  disks: DiskTempMetric[] | null;
  /** 下行数据：是否采集到任一温度 */
  available: boolean;
  /** 下行数据：采集时间（Unix 秒） */
  updated_at: number;
}

/** 主程序（面板进程）运行信息 */
export interface PanelRuntime {
  version: string;
  commit: string;
  build_time: string;
  package: string;
  go_version: string;
  os: string;
  arch: string;
  pid: number;
  start_time: number;
  uptime_sec: number;
  /** CPU 占用（%，多核可超 100，相邻请求间增量采样） */
  cpu_percent: number;
  goroutines: number;
  threads: number;
  /** 常驻内存（MB） */
  rss_mb: number;
  heap_alloc: number;
  heap_sys: number;
  gc_count: number;
  gc_pause_ms: number;
}

/** 体检项级别：error 必须处理 / warning 建议处理 / info 提示 / ok 正常 */
export type SystemCheckLevel = "error" | "warning" | "info" | "ok";

/** 体检项类别：挂载持久化 / 防火墙 / 磁盘容量 / inode / ESP */
export type SystemCheckCategory =
  "fstab" | "firewall" | "disk" | "inode" | "boot";

/** 一条体检结论 */
export interface SystemCheckItem {
  /** 类别 */
  category: SystemCheckCategory;
  /** 级别 */
  level: SystemCheckLevel;
  /** 一句话结论 */
  title: string;
  /** 补充说明（含数值、路径） */
  detail: string;
  /** 关联对象：挂载点 / 设备 / 防火墙实现 */
  target: string;
  /** 处理建议（为空表示无需处理） */
  advice: string;
}

/** 体检等级：优秀 / 良好 / 及格 / 不及格 / 未知（采集降级） */
export type SystemCheckGrade =
  "excellent" | "good" | "pass" | "fail" | "unknown";

/** 一个体检类别的分值明细 */
export interface SystemCheckDimension {
  /** 类别 */
  category: SystemCheckCategory;
  /** 该类别得分（100 - 本类扣分） */
  score: number;
  /** 该类别累计扣分（已封顶） */
  penalty: number;
  /** 本类必须处理条数 */
  error: number;
  /** 本类建议处理条数 */
  warning: number;
  /** 本类提示条数 */
  info: number;
  /** 本类是否已触及扣分上限（再看更多同类项不会再降分） */
  capped: boolean;
}

/** 体检总体分值（扣分制 0~100） */
export interface SystemCheckScore {
  /** 总分 0~100 */
  score: number;
  /** 等级 */
  grade: SystemCheckGrade;
  /** 分值是否可用（采集降级时为 false） */
  available: boolean;
  /** 总扣分 */
  deduction: number;
  /** 各维度明细（扣分多的在前） */
  dimensions: SystemCheckDimension[];
  /** 采集降级 */
  unsupported: boolean;
}

/** 宿主机体检报告 */
export interface SystemCheckReport {
  /** 主机名 */
  hostname: string;
  /** 采集时间（Unix 毫秒） */
  collected_at: number;
  /** 全部体检项（error 在前） */
  items: SystemCheckItem[];
  /** error 条数 */
  error: number;
  /** warning 条数 */
  warning: number;
  /** info 条数 */
  info: number;
  /** 是否通过（无 error 且无 warning） */
  healthy: boolean;
  /** 当前系统不支持体检（非 Linux） */
  unsupported: boolean;
  /** 采集受限说明 */
  notes: string[] | null;
  /** 体检总体分值（采集降级时 available=false） */
  score: SystemCheckScore | null;
}

/** 体检来源类型：本机 / 受管节点 */
export type SystemCheckNodeKind = "local" | "node";

/** 一个节点的体检结果（多节点总览） */
export interface SystemCheckNodeResult {
  /** 节点 UUID（本机为空串） */
  uuid: string;
  /** 节点名（本机为「本机」） */
  name: string;
  /** 来源类型 */
  kind: SystemCheckNodeKind;
  /** 采集是否成功 */
  status: boolean;
  /** 失败原因（status=false 时非空） */
  message: string;
  /** 该节点体检报告（失败时为 null） */
  report: SystemCheckReport | null;
}

/** 多节点体检总览 */
export interface SystemCheckNodeSummary {
  /** 各节点结果（分值从低到高，采集失败的排最后） */
  items: SystemCheckNodeResult[];
  /** 参与体检的节点数（含本机） */
  total: number;
  /** 采集失败的节点数 */
  failed: number;
  /** 成功采集的节点数 */
  available: number;
  /** 平均分（不含失败节点） */
  avg_score: number;
  /** 最低分与其节点名 */
  min_score: number;
  min_node: string;
  /** 总览等级（取最低分节点的等级） */
  grade: SystemCheckGrade;
}
