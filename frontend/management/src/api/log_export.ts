/** 运行日志导出 API（系统设置「运行日志」页使用） */

import { request, requestBlob } from "@/api/client";
import type { LogExportStatus } from "@/types/manager/settings/log_export";

/**
 * 查询日志目录现状与本次导出的收录清单。
 *
 * 后端空目录/目录不可读时会给出 null 切片，这里统一归一化成空数组，
 * 页面就不必在每处渲染前判空。
 */
export async function getLogExportStatus(): Promise<LogExportStatus> {
  const data = await request<LogExportStatus>({
    url: "/manager/settings/log_export",
    method: "GET",
  });
  return {
    ...data,
    files: data.files ?? [],
    excluded: data.excluded ?? [],
  };
}

/** 导出运行日志 ZIP（逐行脱敏后打包） */
export function downloadLogArchive() {
  return requestBlob({
    url: "/manager/settings/log_export/download",
    method: "GET",
  });
}
