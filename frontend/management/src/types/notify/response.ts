/** 站内消息通知类型（对应后端 internal/model/notify） */

export type NotifyLevel = "info" | "warn" | "error";

/** 已读筛选取值（空为全部） */
export type NotifyReadFilter = "" | "unread" | "read";

/** 一条站内消息 */
export interface NotifyMessage {
  id: number;
  level: NotifyLevel;
  title: string;
  content: string;
  created_at: number;
  read: boolean;
}

/** GET /notify/messages 响应 */
export interface NotifyListResult {
  list: NotifyMessage[];
  unread: number;
  total: number;
}

/** GET /notify/unread 响应 */
export interface NotifyUnreadResult {
  count: number;
}

/** POST /notify/read 响应 */
export interface NotifyReadResult {
  marked: number;
  unread: number;
}

/** DELETE /notify/:id 响应 */
export interface NotifyDeleteResult {
  deleted: number;
}

/** 通知中心列表查询参数（GET /notify/messages 分页模式） */
export interface NotifyQuery {
  page?: number;
  size?: number;
  level?: NotifyLevel | "";
  read?: NotifyReadFilter;
}
