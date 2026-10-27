/** 系统设置 — 操作日志（/operation-log） */

/** 一条操作日志 */
export interface OperationLogItem {
  id: number;
  /** 事件分类：write（操作记录）/ login（登录事件）/ block（访问拦截） */
  category: string;
  /** 动作标识：login / login_fail / create / update / delete / block_* … */
  action: string;
  /** 操作账号（匿名为空串） */
  username: string;
  /** HTTP 方法 */
  method: string;
  /** 请求路径（路由模板优先） */
  path: string;
  /** HTTP 状态码 */
  status: number;
  /** 成功：Y / N */
  success: string;
  /** 结果说明 / 失败原因 */
  message: string;
  /** 来源 IP */
  ip_address: string;
  /** 用户代理（截断保存） */
  user_agent: string;
  /** 请求 ID（可与应用日志关联排查） */
  request_id: string;
  /** 耗时（毫秒） */
  cost_ms: number;
  /** 日期 YYYY-MM-DD */
  day: string;
  /** 创建时间（Unix 秒） */
  created: number;
}

/** 列表查询参数 */
export interface OperationLogQuery {
  category?: string;
  action?: string;
  username?: string;
  ip?: string;
  path?: string;
  success?: string;
  day?: string;
  page?: number;
  size?: number;
}

/** 列表结果 */
export interface OperationLogResult {
  list: OperationLogItem[];
  total: number;
  page: number;
  size: number;
}

/** 筛选项取值与中文名 */
export interface OperationLogOption {
  value: string;
  label: string;
}

/** 筛选项元数据 */
export interface OperationLogMeta {
  categories: OperationLogOption[];
  actions: OperationLogOption[];
}
