import type { ListResult } from "../common";

export interface DNSRecord {
  /** 下行数据：记录ID */
  id: number;
  /** 下行数据：所属域名ID */
  domain_id: number;
  /** 下行数据：主机记录名 */
  host: string;
  /** 下行数据：记录类型 */
  type: string;
  /** 下行数据：记录值 */
  value: string;
  /** 下行数据：TTL（秒） */
  ttl: number;
  /** 下行数据：启用状态 */
  status: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：域名 */
  domain_name: string;
  /** 下行数据：完整域名（host + domain） */
  full_domain: string;
}

export type DNSRecordListResult = ListResult<DNSRecord>;

export interface DNSConfigInfo {
  /** 下行数据：DNS 服务商 API 地址 */
  base_url: string;
  /** 下行数据：是否已完成配置 */
  configured: boolean;
  /** 下行数据：脱敏后的密钥 */
  key_masked: string;
}
