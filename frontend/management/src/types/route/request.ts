/** 系统路由管理请求类型（对应后端 internal/model/route 的写请求体） */

/** 新增静态路由 */
export interface RouteCreateParams {
  /** 上行数据：地址族 ipv4/ipv6 */
  family?: string;
  /** 上行数据：目标表，默认 main */
  table?: string;
  /** 上行数据：目标网段或主机地址 */
  destination: string;
  /** 上行数据：下一跳网关 */
  gateway?: string;
  /** 上行数据：出口网卡 */
  device?: string;
  /** 上行数据：度量值 */
  metric?: number;
  /** 上行数据：网关必须直连 */
  on_link?: boolean;
  /** 上行数据：是否写入系统配置持久化 */
  persist?: boolean;
  /** 上行数据：备注 */
  remark?: string;
}

/** 删除静态路由 */
export interface RouteDeleteParams {
  /** 上行数据：地址族 */
  family?: string;
  /** 上行数据：目标表 */
  table?: string;
  /** 上行数据：目标网段 */
  destination: string;
  /** 上行数据：下一跳网关 */
  gateway?: string;
  /** 上行数据：出口网卡 */
  device?: string;
  /** 上行数据：是否同步清理系统配置 */
  persist?: boolean;
}

/** 新增策略路由 */
export interface RoutePolicyCreateParams {
  /** 上行数据：地址族 */
  family?: string;
  /** 上行数据：优先级（0 = 自动取空档） */
  priority?: number;
  /** 上行数据：源地址条件 */
  from?: string;
  /** 上行数据：目标地址条件 */
  to?: string;
  /** 上行数据：防火墙标记条件 */
  fwmark?: string;
  /** 上行数据：查的表 */
  table?: string;
  /** 上行数据：是否持久化 */
  persist?: boolean;
}

/** 删除策略路由 */
export interface RoutePolicyDeleteParams {
  /** 上行数据：地址族 */
  family?: string;
  /** 上行数据：优先级 */
  priority: number;
  /** 上行数据：源地址条件 */
  from?: string;
  /** 上行数据：目标地址条件 */
  to?: string;
  /** 上行数据：防火墙标记条件 */
  fwmark?: string;
  /** 上行数据：查的表 */
  table?: string;
  /** 上行数据：是否同步清理系统配置 */
  persist?: boolean;
}
