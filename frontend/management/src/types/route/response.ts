/** 系统路由管理响应类型（对应后端 internal/model/route） */

/** 权限检测结果（能否读 / 改路由） */
export interface RoutePermission {
  /** 下行数据：能否读取路由 */
  can_read: boolean;
  /** 下行数据：能否修改路由 */
  can_write: boolean;
  /** 下行数据：是否 root */
  is_root: boolean;
  /** 下行数据：有效用户 ID */
  euid: number;
  /** 下行数据：结论说明 */
  reason: string;
  /** 下行数据：如何补齐权限 */
  hint: string;
}

/** 网卡 */
export interface RouteDevice {
  /** 下行数据：网卡名 */
  name: string;
  /** 下行数据：是否 UP */
  up: boolean;
  /** 下行数据：已配置地址（含前缀） */
  address: string[] | null;
  /** 下行数据：是否为默认出口 */
  default: boolean;
}

/** 路由管理状态 */
export interface RouteStatus {
  /** 下行数据：当前环境是否支持 */
  supported: boolean;
  /** 下行数据：iproute2 是否可用 */
  available: boolean;
  /** 下行数据：内核 IPv4 转发是否开启 */
  ip_forward: boolean;
  /** 下行数据：反向路径过滤模式 off/strict/loose */
  rp_filter: string;
  /** 下行数据：读写权限结论 */
  permission: RoutePermission | null;
  /** 下行数据：网卡清单 */
  devices: RouteDevice[] | null;
  /** 下行数据：状态说明 */
  message: string;
}

/** 一条路由 */
export interface RouteRule {
  /** 下行数据：稳定标识 */
  id: string;
  /** 下行数据：地址族 ipv4/ipv6 */
  family: string;
  /** 下行数据：路由表 */
  table: string;
  /** 下行数据：目标网段，default 表示默认路由 */
  destination: string;
  /** 下行数据：下一跳网关 */
  gateway: string;
  /** 下行数据：出口网卡 */
  device: string;
  /** 下行数据：源地址提示 */
  source: string;
  /** 下行数据：度量值 */
  metric: number;
  /** 下行数据：作用域 */
  scope: string;
  /** 下行数据：路由类型 */
  type: string;
  /** 下行数据：来源协议 */
  protocol: string;
  /** 下行数据：是否可管理 */
  managed: boolean;
  /** 下行数据：原始文本 */
  raw: string;
}

/** 策略路由 */
export interface RoutePolicy {
  /** 下行数据：稳定标识 */
  id: string;
  /** 下行数据：优先级 */
  priority: number;
  /** 下行数据：地址族 */
  family: string;
  /** 下行数据：源地址条件 */
  from: string;
  /** 下行数据：目标地址条件 */
  to: string;
  /** 下行数据：防火墙标记条件 */
  fwmark: string;
  /** 下行数据：查的表 */
  table: string;
  /** 下行数据：动作 */
  action: string;
  /** 下行数据：是否内核自动生成 */
  suppress: boolean;
  /** 下行数据：原始文本 */
  raw: string;
}

export interface RouteListResult {
  /** 下行数据：路由列表 */
  list: RouteRule[];
  /** 下行数据：总数 */
  total: number;
}

export interface RoutePolicyListResult {
  /** 下行数据：策略路由列表 */
  list: RoutePolicy[];
  /** 下行数据：总数 */
  total: number;
}

export interface RouteDeviceListResult {
  /** 下行数据：网卡列表 */
  list: RouteDevice[];
}
