/** AI 平台资产 · 下行视图（后端已脱敏，绝不含密钥明文） */

/** 平台（服务商） */
export interface AiPlatform {
  uuid: string;
  key: string;
  name: string;
  base_url: string;
  models_url: string;
  quota_url: string;
  quota_auth_type: string;
  env_key: string;
  api_type: string;
  auth_mode: string;
  default_model: string;
  models: string[];
  icon: string;
  website_url: string;
  api_key_url: string;
  remark: string;
  builtin: boolean;
  sort: number;
  models_synced: number;
  account_count: number;
}

/** 连接状态与余额（最近一次结果） */
export interface AiAccountStatus {
  health_status: "unknown" | "ok" | "slow" | "failed" | string;
  key_valid: boolean;
  response_ms: number;
  http_status: number;
  message: string;
  checked_at: number;
  consecutive_fails: number;
  has_quota: boolean;
  total_granted: number;
  total_used: number;
  total_available: number;
  currency: string;
  account_type: string;
  quota_checked_at: number;
  quota_message: string;
}

/** 平台账户 */
export interface AiAccount {
  uuid: string;
  platform_uuid: string;
  platform_name: string;
  platform_key: string;
  env_key: string;
  name: string;
  key_mask: string;
  has_key: boolean;
  base_url: string;
  quota_url: string;
  model: string;
  verified: boolean;
  enabled: string;
  remark: string;
  updated: number;
  status?: AiAccountStatus;
}

/** 运维助手当前绑定 */
export interface AiBindingView {
  account_uuid: string;
  account?: AiAccount;
}

/** 批量刷新汇总 */
export interface AiRefreshSummary {
  total: number;
  success: number;
  failed: number;
}
