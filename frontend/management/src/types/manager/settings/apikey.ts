/** API Key 管理相关响应类型（自 response.ts 拆分以满足行数规范） */

/** 单个 API Key（与后端 service/apikey Key 对应） */
export interface ApiKeyItem {
  /** 下行数据：唯一标识 */
  id: string;
  /** 下行数据：展示名 */
  name: string;
  /** 下行数据：完整密钥（gpk_ 前缀） */
  key: string;
  /** 下行数据：IP 白名单（IP 或 CIDR 列表） */
  whitelist: string[];
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：备注 */
  remark: string;
  /** 下行数据：创建时间（Unix 秒） */
  created_at: number;
  /** 下行数据：创建人（用户 ID） */
  created_by: string;
}

/** API Key 功能状态 */
export interface ApiKeyState {
  /** 下行数据：总开关是否开启 */
  enabled: boolean;
  /** 下行数据：全部 Key 列表 */
  keys: ApiKeyItem[];
  /** 下行数据：当前请求来源 IP（新建 Key 时作为白名单默认值） */
  client_ip: string;
}
