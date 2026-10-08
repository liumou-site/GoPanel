import type { ListResult } from "@/types/common";

export interface HostNodeItem {
  /** 下行数据：节点ID */
  id: number;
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
}

export type HostNodeListResult = ListResult<HostNodeItem>;
