import type { ListResult } from "@/types/common";

export interface HostNodeItem {
  /** 下行数据：节点 UUID */
  uuid: string;
  /** 下行数据：节点备注名 */
  name: string;
  /** 下行数据：节点地址 */
  address: string;
  /** 下行数据：是否已配置节点接入令牌（凭据明文不下发） */
  has_token: boolean;
  /** 下行数据：节点状态 */
  status: string;
  /** 下行数据：节点 agent 版本 */
  version: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：架构 */
  arch: string;
  /** 下行数据：最近一次检测时间（Unix 秒） */
  last_check_at: number;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：节点自报的最新可用版本（未检查时为空） */
  latest_version: string;
  /** 下行数据：是否可一键升级（未检查时为 false） */
  upgradable: boolean;
  /** 下行数据：最近一次升级检查时间（Unix 秒，0=未检查） */
  upgrade_check_at: number;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
}

export type HostNodeListResult = ListResult<HostNodeItem>;

/**
 * 节点接入令牌下发结果（签发注册命令 / 重置令牌）。
 * token 只在这一次响应里出现，之后服务端无法再还原——务必提示用户立即保存。
 */
export interface HostNodeTokenResult {
  /** 下行数据：节点接入令牌明文（仅此一次） */
  token: string;
}

/** 本机保存接入信息后的注册结果（子节点侧） */
export interface NodeAgentJoinResult {
  /** 下行数据：是否已在主节点完成注册 */
  registered: boolean;
  /** 下行数据：主节点分配的节点 UUID（未注册为空） */
  node_uuid: string;
  /** 下行数据：注册失败说明（接入信息已保存，可重试） */
  warning: string;
}

/** 本机节点接入状态 */
export interface NodeAgentSelf {
  /** 下行数据：是否已保存接入令牌 */
  configured: boolean;
  /** 下行数据：已接入的主节点访问地址（未接入为空） */
  master: string;
  /** 下行数据：本机主机名 */
  hostname: string;
  /** 下行数据：本机 agent 版本 */
  version: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：架构 */
  arch: string;
  /** 下行数据：agent 协议版本 */
  protocol: string;
}

/** 节点配置推送落盘结果 */
export interface NodeConfigResult {
  /** 下行数据：落盘路径 */
  path: string;
  /** 下行数据：写入字节数 */
  size: number;
}

/** 历史监控支持的时间区间 */
export type HostNodeMetricRange = "1h" | "6h" | "24h" | "7d";

/** 节点历史曲线上的一个点（主节点已按区间分桶聚合） */
export interface HostNodeMetricPoint {
  /** 下行数据：桶中心时间（Unix 秒） */
  at: number;
  /** 下行数据：CPU 使用率均值（0-100） */
  cpu_percent: number;
  /** 下行数据：内存使用率均值（0-100） */
  mem_percent: number;
  /** 下行数据：磁盘使用率均值（0-100） */
  disk_percent: number;
  /** 下行数据：1 分钟负载百分比均值（可 >100） */
  load1_pct: number;
  /** 下行数据：接收速率（字节/秒，相邻桶差分） */
  net_rx_rate: number;
  /** 下行数据：发送速率（字节/秒） */
  net_tx_rate: number;
}

/** 节点历史监控序列 */
export interface HostNodeMetricSeries {
  /** 下行数据：节点 UUID */
  uuid: string;
  /** 下行数据：归一化后的区间标识 */
  range: HostNodeMetricRange;
  /** 下行数据：查询起点（Unix 秒） */
  from: number;
  /** 下行数据：查询终点（Unix 秒） */
  to: number;
  /** 下行数据：分桶宽度（秒） */
  interval_sec: number;
  /** 下行数据：区间内原始样本数 */
  sample_count: number;
  /** 下行数据：样本保留窗口（秒） */
  retention_sec: number;
  /** 下行数据：聚合后的曲线点 */
  points: HostNodeMetricPoint[];
}

/**
 * 单个节点的 Agent 升级状态。
 *
 * upgradable 的判定在节点侧完成：有更新 **且** 未被忽略 **且** 有可用附件
 * （method 非 manual），三者缺一不可。
 */
export interface HostNodeUpgradeView {
  /** 下行数据：节点 UUID */
  uuid: string;
  /** 下行数据：节点名称 */
  name: string;
  /** 下行数据：节点当前版本 */
  current_version: string;
  /** 下行数据：节点自报的最新可用版本（取不到时为空） */
  latest_version: string;
  /** 下行数据：是否有新版本（含被忽略的） */
  has_update: boolean;
  /** 下行数据：该版本是否被节点侧忽略 */
  ignored: boolean;
  /** 下行数据：是否可一键升级 */
  upgradable: boolean;
  /** 下行数据：节点更新方式 binary / docker / manual */
  method: string;
  /** 下行数据：节点给出的说明文案（不可升级时为原因） */
  message: string;
  /** 下行数据：节点是否支持进程内自重启 */
  restartable: boolean;
  /** 下行数据：节点上是否已有待生效的升级包 */
  pending: boolean;
  /** 下行数据：节点上是否有升级任务正在执行 */
  running: boolean;
  /** 下行数据：本次检查时间（Unix 秒） */
  checked_at: number;
}

/** 批量升级中单个节点的结果 */
export interface HostNodeUpgradeItem {
  /** 下行数据：节点 UUID */
  uuid: string;
  /** 下行数据：节点名称 */
  name: string;
  /** 下行数据：是否成功 */
  success: boolean;
  /** 下行数据：结果说明（失败原因原样带出） */
  message: string;
}

/** 批量检查 / 批量升级的汇总结果 */
export interface HostNodeUpgradeBatchResult {
  /** 下行数据：参与节点数 */
  total: number;
  /** 下行数据：成功数 */
  succeeded: number;
  /** 下行数据：失败数 */
  failed: number;
  /** 下行数据：逐节点明细 */
  items: HostNodeUpgradeItem[];
}
