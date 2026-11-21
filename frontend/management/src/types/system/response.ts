/** 网卡地址 */
export interface NICAddress {
  /** 下行数据：网卡名 */
  nic: string;
  /** 下行数据：网卡 IP 地址 */
  address: string;
  /** 下行数据：是否虚拟网卡（docker / 网桥 / VPN 隧道），首页网络卡片默认不展示 */
  virtual?: boolean;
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

/** 单张 NVIDIA GPU 的实时指标（数据来自 nvidia-smi） */
export interface GPUInfo {
  /** 下行数据：卡序号 */
  index: number;
  /** 下行数据：卡 UUID */
  uuid: string;
  /** 下行数据：型号 */
  name: string;
  /** 下行数据：驱动版本 */
  driver_version: string;
  /** 下行数据：显存总量（字节） */
  memory_total: number;
  /** 下行数据：已用显存（字节） */
  memory_used: number;
  /** 下行数据：可用显存（字节） */
  memory_free: number;
  /** 下行数据：GPU 利用率（0-100） */
  utilization: number;
  /** 下行数据：显存利用率（0-100） */
  memory_util: number;
  /** 下行数据：温度（摄氏度） */
  temperature: number;
  /** 下行数据：风扇转速（0-100，不支持时为 0） */
  fan_speed: number;
  /** 下行数据：当前功耗（瓦） */
  power_draw: number;
  /** 下行数据：功耗上限（瓦） */
  power_limit: number;
  /** 下行数据：图形核心频率（MHz） */
  graphics_clock: number;
  /** 下行数据：显存频率（MHz） */
  memory_clock: number;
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
  /** 下行数据：NVIDIA GPU 指标（无 GPU / 驱动缺失时为空数组） */
  gpu?: GPUInfo[];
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

/** 体检相关类型见 ./check，此处转发以保持既有引用路径可用。 */
export type {
  JournalConfig,
  SystemCheckCategory,
  SystemCheckDimension,
  SystemCheckGrade,
  SystemCheckItem,
  SystemCheckLevel,
  SystemCheckNodeKind,
  SystemCheckNodeResult,
  SystemCheckNodeSummary,
  SystemCheckReport,
  SystemCheckScore,
} from "./check";
