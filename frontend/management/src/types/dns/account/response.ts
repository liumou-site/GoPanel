import type { ListResult } from "../../common";

export interface CertProviderItem {
  /** 下行数据：CA 选项值 */
  value: string;
  /** 下行数据：CA 展示名 */
  label: string;
  /** 下行数据：CA 目录地址 */
  endpoint: string;
  /** 下行数据：是否支持 DNS-01 验证 */
  support_dns: boolean;
  /** 下行数据：说明文案 */
  desc: string;
}

export interface DNSAccountItem {
  /** 下行数据：账号ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：账号备注名 */
  name: string;
  /** 下行数据：DNS 服务商标识 */
  provider: string;
  /** 下行数据：服务商展示名 */
  provider_name: string;
  /** 下行数据：证书签发 CA 标识 */
  cert_provider: string;
  /** 下行数据：证书签发 CA 展示名 */
  cert_provider_name: string;
  /** 下行数据：证书签发 CA 自定义地址 */
  cert_endpoint: string;
  /** 下行数据：脱敏后的 AccessKey（凭据明文不下发；编辑时留空表示沿用原值） */
  access_key_mask: string;
  /** 下行数据：地域 */
  region: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：是否启用 */
  enabled: string;
  /** 下行数据：是否已设置 AccessSecret */
  has_secret: boolean;
  /** 下行数据：是否已设置 API Token */
  has_token: boolean;
  /** 下行数据：脱敏后的 AccessSecret */
  secret_mask: string;
  /** 下行数据：脱敏后的 API Token */
  token_mask: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
}

export type DNSAccountListResult = ListResult<DNSAccountItem>;

/** 下行数据：DNS 账号连接测试结果 */
export interface DNSAccountTestResult {
  /** 是否连通 */
  ok: boolean;
  /** 结果描述（失败时为厂商错误摘要） */
  message: string;
  /** 探测耗时（毫秒） */
  latency_ms: number;
  /** 实际使用的厂商标识 */
  provider: string;
}

export interface DNSProviderItem {
  /** 下行数据：服务商标识 */
  value: string;
  /** 下行数据：服务商展示名 */
  label: string;
  /** 下行数据：是否需要 AccessKey */
  need_access_key: boolean;
  /** 下行数据：是否需要 AccessSecret */
  need_secret: boolean;
  /** 下行数据：是否需要 API Token */
  need_token: boolean;
  /** 下行数据：是否需要地域 */
  need_region: boolean;
  /** 下行数据：AccessKey 输入提示 */
  access_key_hint: string;
  /** 下行数据：AccessSecret 输入提示 */
  secret_hint: string;
  /** 下行数据：API Token 输入提示 */
  token_hint: string;
  /** 下行数据：地域输入提示 */
  region_hint: string;
  /** 下行数据：官方接入说明页（如何获取凭据），空表示无 */
  docs_url: string;
  /** 下行数据：该厂商可绑定的证书渠道（自有证书服务在前，ACME 兜底） */
  cert_channels: string[];
  /** 下行数据：默认证书渠道（有自有证书服务的厂商默认走自家接口） */
  default_cert_channel: string;
}
