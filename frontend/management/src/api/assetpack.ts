/**
 * 导入导出 API
 *
 * 导出与导入都走后台任务：全量档要打包整个数据库（上限 1GB），
 * 同步请求必然撞前端 15 秒超时。接口只创建任务并返回 task_id：
 * - 导出：后台打包 → 任务成功后调 downloadExport 取 JSON / ZIP 产物（保留 24 小时）
 * - 导入：上传包落临时文件 → 后台导入 → 全量包需重启面板生效
 * - 校验：同步返回引用完整性报告，不写库
 */
import { request } from "@/api/client";
import type { AssetReport } from "@/types/assetpack/assetpack";

/** 导出范围：仅资产 / 全量（含数据库快照） */
export type ExportScope = "assets" | "full";

/** 创建导出任务，返回任务 ID */
export function createExportTask(scope: ExportScope) {
  return request<{ task_id: string; scope: string }>({
    url: "/assetpack/export",
    method: "POST",
    params: { scope },
  });
}

/** 下载导出产物（任务成功后调用，交给浏览器原生下载） */
export function downloadExport(taskId: string) {
  const base = `${import.meta.env.BASE_URL || "/"}api`.replace(/\/+/g, "/");
  const url = `${base}/assetpack/download?task_id=${encodeURIComponent(taskId)}`;
  const a = document.createElement("a");
  a.href = url;
  a.rel = "noopener";
  a.download = "";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

/** 创建导入任务（上传 JSON / ZIP，返回任务 ID） */
export function createImportTask(formData: FormData) {
  return request<{ task_id: string; message: string }>({
    url: "/assetpack/import",
    method: "POST",
    data: formData,
    // 上传本身仍要等（把包传到服务端），但解包落库已在后台跑
    timeout: 300000,
    requestOptions: { joinTime: false },
  });
}

/** 校验导入包（同步，不写库） */
export function validatePackageFile(file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<AssetReport>({
    url: "/assetpack/validate",
    method: "POST",
    data: form,
    timeout: 300000,
    requestOptions: { joinTime: false },
  });
}
