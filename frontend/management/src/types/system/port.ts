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
