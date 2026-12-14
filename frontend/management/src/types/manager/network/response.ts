import type { ListResult } from "@/types/common";

export interface UpstreamItem {
  /** 下行数据：上游组ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：上游组名 */
  name: string;
  /** 下行数据：负载均衡策略（round_robin/ip_hash/least_conn/random） */
  load_balance: string;
  /** 下行数据：默认权重 */
  weight: number;
  /** 下行数据：最大失败次数 */
  max_fails: number;
  /** 下行数据：失败超时时间（秒） */
  fail_timeout: number;
  /** 下行数据：健康检查开关 */
  health_check: string;
  /** 下行数据：健康检查路径 */
  health_path: string;
  /** 下行数据：启用状态 */
  status: string;
  /** 下行数据：在线状态 */
  online: string;
  /** 下行数据：最近一次检测时间（Unix 秒） */
  last_check_at: number;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段 */
  extra_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 节点数（列表接口带出，节点是唯一事实来源） */
  node_count?: number;
  /** 节点 dial 汇总（host:port，空格分隔） */
  dial?: string;
}

export type UpstreamListResult = ListResult<UpstreamItem>;

/** 单节点健康检测结果（online 为空表示跳过未探测、保留原状态） */
export interface UpstreamNodeCheckResult {
  /** 下行数据：节点UUID */
  node_uuid: string;
  /** 下行数据：节点名称 */
  name: string;
  /** 下行数据：探测地址 */
  dial: string;
  /** 下行数据：on/off */
  online: string;
  /** 下行数据：耗时（毫秒，失败为 0） */
  latency: number;
  /** 下行数据：失败/跳过原因 */
  error?: string;
}

/** 单上游健康检测结果 */
export interface UpstreamCheckResult {
  /** 下行数据：上游组UUID */
  upstream_uuid: string;
  /** 下行数据：上游名称 */
  name: string;
  /** 下行数据：整体在线状态（on=任一启用节点在线） */
  online: string;
  /** 下行数据：逐节点结果 */
  nodes: UpstreamNodeCheckResult[];
}

/** 全量检测汇总 */
export interface UpstreamHealthSummary {
  /** 下行数据：检测的上游组数 */
  total: number;
  /** 下行数据：在线组数 */
  online: number;
  /** 下行数据：离线组数 */
  offline: number;
}

/** 后端节点（全局基础资源，独立于上游存在，可被多个上游绑定复用） */
export interface UpstreamNodeItem {
  /** 下行数据：节点ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：节点名称（唯一） */
  name: string;
  /** 下行数据：节点协议（http/https/tcp/grpc） */
  protocol: string;
  /** 下行数据：节点地址（IP 或域名） */
  address: string;
  /** 下行数据：节点端口 */
  port: number;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：来源应用标识（商店安装自动创建时写入），可选 */
  app_ident?: string;
  /** 下行数据：启用状态（enabled/disabled），可选 */
  status?: string;
  /** 下行数据：在线状态（on/off/unknown），可选 */
  online?: string;
  /** 下行数据：最近一次检测时间（Unix 秒），可选 */
  last_check_at?: number;
  /** 下行数据：创建时间（Unix 秒），可选 */
  created?: number;
}

/** 上游与后端节点的绑定项（权重/备用在绑定上配置） */
export interface UpstreamNodeBinding {
  /** 上行参数：节点资源UUID */
  node_uuid: string;
  /** 上行参数：权重（0 落库取默认 1） */
  weight: number;
  /** 上行参数：是否备用节点（on/off） */
  backup: string;
}

/** 上游详情中的绑定节点视图（节点资源字段 + 该绑定的权重/备用；uuid 即标识） */
export interface UpstreamNodeBindingView extends UpstreamNodeItem {
  /** 下行数据：该绑定的权重 */
  weight: number;
  /** 下行数据：是否备用节点（on/off） */
  backup: string;
}

export interface IpWhitelistItem {
  /** 下行数据：记录ID */
  id: number;
  /** 下行数据：IP 地址 */
  ip: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段 */
  extra_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

export type IpWhitelistListResult = ListResult<IpWhitelistItem>;

export interface IpBlacklistItem {
  /** 下行数据：IP 地址 */
  ip: string;
  /** 下行数据：连续失败次数 */
  failures: number;
  /** 下行数据：锁定截止时间（Unix 秒） */
  lockedUntil: number;
  /** 下行数据：剩余锁定秒数 */
  remaining: number;
}

export interface IpBlacklistResult {
  /** 下行数据：黑名单列表 */
  list: IpBlacklistItem[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：黑名单功能是否启用 */
  enabled: boolean;
  /** 下行数据：黑名单配置 */
  config: {
    /** 最大失败次数 */
    maxFailures: number;
    /** 锁定时长（秒） */
    lockSeconds: number;
  };
}

export interface SafeEntryInfo {
  /** 下行数据：是否启用安全入口 */
  enabled: boolean;
  /** 下行数据：安全入口路径 */
  path: string;
  /** 下行数据：登录页地址 */
  loginUrl: string;
  /** 下行数据：更新时间（Unix 秒） */
  updatedAt: number;
}

export interface HostAllowlistConfig {
  /** 下行数据：是否启用访问 URL 白名单 */
  enabled: boolean;
  /** 下行数据：白名单主机（域名 / IP，不含端口；支持 *. 前缀通配子域） */
  hosts: string[];
  /** 下行数据：更新时间（Unix 秒） */
  updatedAt: number;
}
