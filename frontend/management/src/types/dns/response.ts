import type { ListResult } from "@/types/common";

/** 解析记录数据源类型 */
export type DNSRecordSourceKind = "dnsgo" | "account";

/** 解析记录数据源状态（GET /manager/dns/sources 返回项；仅 ok=true 可查询） */
export interface DNSRecordSource {
  kind: DNSRecordSourceKind;
  /** dnsgo 固定 dnsgo；account 为账号 UUID */
  id: string;
  /** 展示名 */
  name: string;
  /** 云厂商标识（account 源） */
  provider?: string;
  ok: boolean;
  /** 异常原因（ok=false 时） */
  message?: string;
}

/** 统一解析记录视图（dns-go 与云平台源共用） */
export interface DNSRecordItem {
  id: string;
  /** 主域名（云平台源） */
  domain?: string;
  /** 完整域名（dns-go 源） */
  full_domain?: string;
  /** 主机记录（@ 为根域名） */
  host: string;
  type: string;
  value: string;
  ttl: number;
  /** 启用 / 暂停 / active…（随源透传） */
  status?: string;
  remark?: string;
}

export interface DNSRecordPage {
  list: DNSRecordItem[];
  total: number;
  page: number;
  size: number;
}

export type DNSRecordListResult = ListResult<DNSRecordItem>;

export interface DNSConfigInfo {
  /** 下行数据：DNS 服务商 API 地址 */
  base_url: string;
  /** 下行数据：是否已完成配置 */
  configured: boolean;
  /** 下行数据：脱敏后的密钥 */
  key_masked: string;
}
