/** API Key 管理相关响应类型（自 response.ts 拆分以满足行数规范） */

/** API Key 单资源权限 */
export interface ApiKeyPermission {
  /** 资源标识，如 manager/container */
  resource: string;
  /** 动作集合：read / write */
  actions: string[];
}

/** API Key 可授予的业务资源（后端 Catalog 返回） */
export interface ApiKeyScopeOption {
  resource: string;
  label: string;
  description: string;
  actions: string[];
}

/** 单个 API Key（与后端 service/apikey Key 对应） */
export interface ApiKeyItem {
  /** 下行数据：唯一标识 */
  id: string;
  /** 下行数据：展示名 */
  name: string;
  /** 下行数据：完整密钥（仅创建/轮换响应返回一次，列表为空） */
  key?: string;
  /** 下行数据：脱敏密钥（gpk_****abcd） */
  key_mask?: string;
  /** 过期时间（Unix 秒，0/缺失表示不过期） */
  expires_at?: number;
  /** 最近轮换时间（Unix 秒） */
  rotated_at?: number;
  /** 下行数据：IP 白名单（IP 或 CIDR 列表） */
  whitelist: string[];
  /** 下行数据：业务权限；旧 Key 为空表示未配置（全部拒绝） */
  permissions: ApiKeyPermission[] | null;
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
  /** 下行数据：可授予的业务资源目录 */
  catalog: ApiKeyScopeOption[];
  /** 下行数据：当前请求来源 IP（新建 Key 时作为白名单默认值） */
  client_ip: string;
}
