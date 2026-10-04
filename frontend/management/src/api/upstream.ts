/** 上游资产 API，对应后端 /upstream REST 路由 */

import { request, requestBlob } from "@/api/client";
import type { UpstreamSubmitData } from "@/types/manager/network/request";
import type {
  UpstreamCheckResult,
  UpstreamHealthSummary,
  UpstreamItem,
  UpstreamListResult,
  UpstreamNodeItem,
} from "@/types/manager/network/response";

export function getUpstreamList(params: {
  page?: number;
  size?: number;
  /** 名称模糊匹配 */
  like_name?: string;
  /** 状态：enabled / disabled */
  status?: string;
  /** 在线状态：on / off */
  online?: string;
  /** 协议：http / https / tcp */
  protocol?: string;
  /** 后端节点地址/名称模糊匹配 */
  node?: string;
}) {
  return request<UpstreamListResult>({
    url: "/upstream",
    method: "GET",
    params,
  });
}

export function getUpstreamAll() {
  return request<UpstreamItem[]>({
    url: "/upstream/all",
    method: "GET",
  });
}

export function addUpstream(data: UpstreamSubmitData) {
  return request<{ id: number }>({
    url: "/upstream",
    method: "POST",
    data,
  });
}

export function editUpstream(id: number, data: UpstreamSubmitData) {
  return request<void>({
    url: `/upstream/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteUpstream(id: number) {
  return request<{ unbound: number }>({
    url: `/upstream/${id}`,
    method: "DELETE",
  });
}

/** 全量检测：并发探测全部启用上游的节点并落库在线状态 */
export function checkUpstreamAll() {
  return request<UpstreamHealthSummary>({
    url: "/upstream/check",
    method: "POST",
  });
}

/** 单组针对性检测：探测指定上游的全部启用节点，返回逐节点结果 */
export function checkUpstream(id: number) {
  return request<UpstreamCheckResult>({
    url: `/upstream/${id}/check`,
    method: "POST",
  });
}

export function getUpstreamNodeList(
  upstreamId: number,
  params?: {
    /** 上行参数：页码，可选 */
    page?: number;
    /** 上行参数：每页条数，可选 */
    size?: number;
  },
) {
  return request<UpstreamListResult & { list: UpstreamNodeItem[] }>({
    url: `/upstream/${upstreamId}/nodes`,
    method: "GET",
    params,
  });
}

export function addUpstreamNode(upstreamId: number, data: UpstreamNodeItem) {
  return request<{ id: number }>({
    url: `/upstream/${upstreamId}/nodes`,
    method: "POST",
    data,
  });
}

export function editUpstreamNode(id: number, data: UpstreamNodeItem) {
  return request<void>({
    url: `/upstream/nodes/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteUpstreamNode(id: number) {
  return request<void>({
    url: `/upstream/nodes/${id}`,
    method: "DELETE",
  });
}

/** 上游导入结果统计 */
export interface UpstreamImportResult {
  /** 文件中的上游组数 */
  total: number;
  /** 成功创建的组数 */
  created: number;
  /** 跳过数（同名上游已存在） */
  skipped: number;
  /** 失败明细（CSV 行号 + 原因） */
  failed: { row: number; reason: string }[];
}

/** 下载 CSV 附件的通用处理（触发浏览器保存） */
function saveCSV(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}

/** 导出全部上游为 CSV（浏览器直接下载） */
export async function exportUpstreams() {
  const blob = await requestBlob({
    url: "/upstream/export",
    method: "GET",
    responseType: "blob",
  });
  saveCSV(blob, "gopanel-upstreams.csv");
}

/** 下载导入模板 CSV（浏览器直接下载） */
export async function downloadUpstreamTemplate() {
  const blob = await requestBlob({
    url: "/upstream/import_template",
    method: "GET",
    responseType: "blob",
  });
  saveCSV(blob, "gopanel-upstream-import-template.csv");
}

/** 批量导入上游（上传按模板填写的 CSV） */
export function importUpstreams(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return request<UpstreamImportResult>({
    url: "/upstream/import",
    method: "POST",
    data: formData,
    requestOptions: { joinTime: false },
  });
}
