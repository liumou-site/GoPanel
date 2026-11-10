/** AI 平台资产 · 上行请求 */

/** 新增/编辑平台；uuid 为空表示新增 */
export interface AiPlatformSave {
  uuid?: string;
  key: string;
  name: string;
  base_url?: string;
  models_url?: string;
  quota_url?: string;
  quota_auth_type?: string;
  env_key?: string;
  api_type?: string;
  auth_mode?: string;
  default_model?: string;
  /**
   * 可用模型清单：只由官方 /models 接口同步写入，前端表单不提交该字段
   * （留空 = 保留库里已同步的结果）。
   */
  models?: string[];
  icon?: string;
  website_url?: string;
  api_key_url?: string;
  remark?: string;
  sort?: number;
}

/**
 * 拉取官方模型清单（只读，不落库）。
 * api_key 留空时复用 account_uuid 已保存的密钥。
 */
export interface AiModelProbeInput {
  account_uuid?: string;
  api_key?: string;
  base_url?: string;
}

/** 新增/编辑账户；api_key 留空沿用已保存密钥 */
export interface AiAccountSave {
  uuid?: string;
  platform_uuid: string;
  name: string;
  api_key?: string;
  base_url?: string;
  quota_url?: string;
  model?: string;
  remark?: string;
  enabled?: string;
}

/** 账户列表筛选 */
export interface AiAccountQuery {
  keyword?: string;
  platform_uuid?: string;
  verified_only?: boolean;
}

/** 刷新类型 */
export type AiRefreshKind = "all" | "health" | "quota";

export interface AiRefreshInput {
  account_uuid?: string;
  kind?: AiRefreshKind;
}
