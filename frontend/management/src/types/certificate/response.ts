import type { ListResult } from "@/types/common";

export interface CertificateItem {
  /** 下行数据：证书ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：证书备注名 */
  name: string;
  /** 下行数据：绑定域名列表 */
  domains: string[];
  /** 下行数据：来源类型标识 */
  source: string;
  /** 下行数据：来源展示名 */
  source_name: string;
  /** 下行数据：签发机构 */
  issuer: string;
  /** 下行数据：证书序列号 */
  serial: string;
  /** 下行数据：证书指纹 */
  fingerprint: string;
  /** 下行数据：生效起始时间（Unix 秒） */
  not_before: number;
  /** 下行数据：过期时间（Unix 秒） */
  not_after: number;
  /** 下行数据：密钥类型 */
  key_type: string;
  /** 下行数据：是否自动续期 */
  auto_renew: string;
  /** 下行数据：有效期（年），可选 */
  expire_years?: number;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 下行数据：是否已过期 */
  expired: boolean;
  /** 剩余天数，-1 表示未设置有效期 */
  expires_in: number;
  /** 被反向代理站点引用的次数 */
  bound_count: number;
  /** 是否由面板私有 CA 签发 */
  self_signed: boolean;
  /** ACME CA 标识（云平台签发时有效） */
  ca: string;
  /** ACME CA 展示名 */
  ca_name: string;
  /** 自定义 ACME 目录地址 */
  ca_endpoint: string;
  /** DNS-01 验证使用的云平台 DNS 账号 */
  dns_account_uuid: string;
  /** ACME 账号邮箱 */
  acme_email: string;
  /** 最近一次自动续期时间（Unix 秒） */
  last_renewed: number;
  /** 最近一次签发/续期失败原因 */
  last_error: string;
  /** 是否支持无人值守自动续签 */
  auto_renewable: boolean;
  /** 续签节点说明 */
  renew_node_label: string;
}

export interface ACMECAItem {
  /** 下行数据：CA 选项值 */
  value: string;
  /** 下行数据：CA 展示名 */
  label: string;
  /** 下行数据：CA 目录地址（ACME 标准协议通道使用） */
  endpoint: string;
  /** 下行数据：说明文案 */
  desc: string;
  /** 下行数据：该 CA 必须使用的 DNS 账号厂商，空表示官方 CA（任意厂商账号可用） */
  provider: string;
}

export interface RenewNodeStatus {
  /** 下行数据：距过期天数 */
  days: number;
  /** 下行数据：该区间证书数 */
  total: number;
}

export interface RenewSettingsInfo {
  /** 下行数据：续期设置 */
  settings: {
    /** 是否启用自动续期 */
    enabled: boolean;
    /** 提前多少天续期 */
    before_days: number;
    /** 失败后是否重试 */
    retry_enabled: boolean;
    /** 重试间隔（分钟） */
    interval_minutes: number;
    /** 最近更新时间（Unix 秒） */
    updated_at: number;
  };
  /** 下行数据：续签节点（天数列表） */
  nodes: number[];
  /** 下行数据：续签节点说明 */
  label: string;
}

export type CertificateListResult = ListResult<CertificateItem>;

export interface CertificateStatusInfo {
  /** 下行数据：证书总数 */
  total: number;
  /** 下行数据：私有 CA 签发数 */
  internal: number;
  /** 下行数据：手动上传数 */
  manual: number;
  /** 下行数据：ACME 签发数 */
  acme: number;
  /** 下行数据：已过期数 */
  expired: number;
  /** 下行数据：即将过期数 */
  expiring: number;
  /** 下行数据：私有 CA 是否就绪 */
  ca_ready: boolean;
  /** 下行数据：私有 CA 生效起始（Unix 秒） */
  ca_not_before: number;
  /** 下行数据：私有 CA 过期时间（Unix 秒） */
  ca_not_after: number;
  /** 支持自动续签的证书数 */
  auto_renewable: number;
  /** 最近一次续期失败的证书数 */
  renew_failed: number;
  /** 下行数据：自动续期是否开启 */
  renew_enabled: boolean;
  /** 下行数据：续签节点（天数列表） */
  renew_nodes: number[];
  /** 下行数据：续签节点说明 */
  renew_node_label: string;
  /** 下行数据：重试间隔（分钟） */
  renew_interval: number;
  /** 下行数据：各节点证书数统计 */
  nodes: RenewNodeStatus[];
}
