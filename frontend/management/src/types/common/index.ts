/**
 * 跨模块共享类型。
 *
 * ListResult<T> 收口后端分页响应的统一形状（对齐 AuthorizationManagement）：
 *   { items, total, page, page_size, total_pages }
 * 此前 14 个模块各自定义了形状完全相同的 XxxListResult，改为 `ListResult<Xxx>` 别名。
 */
export interface ListResult<T> {
  /** 下行数据：数据列表 */
  items: T[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：当前页码 */
  page: number;
  /** 下行数据：每页条数 */
  page_size: number;
  /** 下行数据：总页数 */
  total_pages: number;
}
