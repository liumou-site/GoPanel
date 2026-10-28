/** 监听端口信息 */
export interface ListeningPort {
  /** 下行数据：端口号 */
  port: number;
  /** 下行数据：协议 tcp/udp */
  protocol: "tcp" | "udp" | string;
  /** 下行数据：地址族 ipv4/ipv6 */
  family: string;
  /** 下行数据：监听地址 */
  address: string;
  /** 下行数据：是否对外暴露 */
  expose: boolean;
  /** 下行数据：占用进程PID */
  pid: number;
  /** 下行数据：进程名 */
  process: string;
  /** 下行数据：进程可执行文件路径 */
  path: string;
  /** 下行数据：完整命令行 */
  cmdline: string;
  /** 下行数据：运行用户 */
  user: string;
  /** 防火墙放行状态：allowed / denied / unknown / disabled / none */
  firewall: string;
  /** 下行数据：防火墙是否放行 */
  firewall_ok: boolean;
  /** 下行数据：关联防火墙后端规则ID */
  firewall_id: string;
  /** 下行数据：关联规则ID */
  rule_id: string;
}

/** 端口汇总 */
export interface PortSummary {
  /** 下行数据：端口总数 */
  total: number;
  /** 下行数据：tcp 端口数 */
  tcp: number;
  /** 下行数据：udp 端口数 */
  udp: number;
  /** 下行数据：对外暴露数 */
  expose: number;
  /** 下行数据：无主进程数 */
  unowned: number;
  /** 下行数据：受保护数 */
  protected: number;
  /** 下行数据：未覆盖数 */
  uncovered: number;
  /** 下行数据：各协议计数 */
  protocols: Record<string, number>;
}

/** 防火墙状态（复用防火墙模块结构，展示端口放行状态用） */
export interface PortFirewallStatus {
  /** 下行数据：后端实现 */
  backend: string;
  /** 下行数据：是否可用 */
  available: boolean;
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：是否支持 */
  supported: boolean;
  /** 下行数据：状态说明 */
  message: string;
}

/** 端口列表结果（在通用分页形状上追加端口采集/汇总信息） */
export interface PortListResult {
  /** 下行数据：端口列表 */
  list: ListeningPort[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：汇总统计 */
  summary: PortSummary;
  /** 下行数据：防火墙状态（无防火墙时为 null） */
  firewall: PortFirewallStatus | null;
  /** 下行数据：采集是否成功 */
  collect_ok: boolean;
  /** 下行数据：采集说明 */
  collect_msg: string;
}

/** 命中的防火墙规则 */
export interface PortFirewallRule {
  /** 下行数据：规则ID */
  id: string;
  /** 下行数据：后端实现 */
  backend: string;
  /** 下行数据：动作 */
  action: string;
  /** 下行数据：方向 */
  direction: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 下行数据：端口 */
  port: string;
  /** 下行数据：来源 */
  source: string;
  /** 下行数据：目标 */
  dest: string;
  /** 下行数据：原始规则文本 */
  raw: string;
}

/** 端口详情结果 */
export interface PortDetailResult {
  /** 下行数据：端口详情 */
  port: ListeningPort;
  /** 下行数据：命中的防火墙规则（无则为 null） */
  rules: PortFirewallRule[] | null;
}

/** 进程实时网速条目 */
export interface ProcessNetSpeed {
  /** 下行数据：进程号 */
  pid: number;
  /** 下行数据：进程名 */
  process: string;
  /** 下行数据：计入速率的有效连接数 */
  conns: number;
  /** 下行数据：上传速度（字节/秒） */
  up: number;
  /** 下行数据：下载速度（字节/秒） */
  down: number;
}

/** 进程网速查询结果 */
export interface PortNetSpeedResult {
  /** 下行数据：ss 命令是否可用 */
  available: boolean;
  /** 下行数据：不可用时的提示 */
  msg: string;
  /** 下行数据：本次速率的采样间隔（毫秒） */
  interval_ms: number;
  /** 下行数据：采样时间（Unix 秒） */
  sampled_at: number;
  /** 下行数据：按总速率降序的进程列表 */
  list: ProcessNetSpeed[];
  /** 下行数据：进程数量 */
  total: number;
}

/** 端口一键放行结果 */
export interface PortReleaseResult {
  /** 下行数据：放行的端口号 */
  port: number;
  /** 下行数据：协议 tcp/udp */
  protocol: string;
  /** 下行数据：实际下发的防火墙实现 */
  backend: string;
  /** 下行数据：是否已有放行规则（true = 本次未重复下发） */
  existed: boolean;
  /** 下行数据：结果说明（可直接展示） */
  message: string;
}
