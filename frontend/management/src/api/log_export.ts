/** 运行日志导出 API（系统设置「运行日志」页使用） */

import { request, requestBlob } from "@/api/client";
import type { LogExportStatus } from "@/types/manager/settings/log_export";

/** 查询日志目录现状与本次导出的收录清单 */
export function getLogExportStatus() {
  return request<LogExportStatus>({
    url: "/manager/settings/log_export",
    method: "GET",
  });
}

/** 导出运行日志 ZIP（逐行脱敏后打包） */
export function downloadLogArchive() {
  return requestBlob({
    url: "/manager/settings/log_export/download",
    method: "GET",
  });
}
