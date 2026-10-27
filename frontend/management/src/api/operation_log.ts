/** 操作日志 API：列表 / 筛选项 / 按保留天数清理 */

import { request } from "@/api/client";
import type {
  OperationLogMeta,
  OperationLogQuery,
  OperationLogResult,
} from "@/types/manager/settings/operation_log";

export function getOperationLogs(query: OperationLogQuery) {
  return request<OperationLogResult>({
    url: "/operation-log",
    method: "GET",
    params: query,
  });
}

export function getOperationLogMeta() {
  return request<OperationLogMeta>({
    url: "/operation-log/meta",
    method: "GET",
  });
}

/** 清理历史日志：all=true 清空，否则按 keepDays 保留 */
export function cleanOperationLogs(keepDays: number, all = false) {
  return request<{ deleted: number; keepDays: number }>({
    url: "/operation-log",
    method: "DELETE",
    data: { keepDays, all },
  });
}
