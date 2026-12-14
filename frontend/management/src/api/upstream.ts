/** 上游资产 API，对应后端 /upstream REST 路由 */

import { request, requestBlob } from "@/api/client";
import type { UpstreamSubmitData } from "@/types/manager/network/request";
import type {
  UpstreamCheckResult,
  UpstreamHealthSummary,
  UpstreamItem,
  UpstreamListResult,
  UpstreamNodeBindingView,
  UpstreamNodeCheckResult,
  UpstreamNodeItem,
} from "@/types/manager/network/response";

/** 后端节点资源列表结果 */
export type UpstreamNodeListResult = UpstreamListResult & {
  list: UpstreamNodeItem[];
};

export function getUpstreamList(params: {
  page?: number;
  size?: number;
  /** 名称模糊匹配 */
  like_name?: string;
  /** 状态：enabled / disabled */
  status?: string;
  /** 在线状态：on / off */
  online?: string;
  /** 节点协议（按绑定的后端节点过滤）：http / https / tcp / grpc */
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
  return request<{ uuid: string }>({
    url: "/upstream",
    method: "POST",
    data,
  });
}

export function editUpstream(uuid: string, data: UpstreamSubmitData) {
  return request<void>({
    url: `/upstream/${uuid}`,
    method: "PUT",
    data,
  });
}

export function deleteUpstream(uuid: string) {
  return request<{ unbound: number }>({
    url: `/upstream/${uuid}`,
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
export function checkUpstream(uuid: string) {
  return request<UpstreamCheckResult>({
    url: `/upstream/${uuid}/check`,
    method: "POST",
  });
}

/** 上游详情（含绑定的后端节点视图：节点字段 + 绑定权重/备用） */
export function getUpstreamDetail(uuid: string) {
  return request<UpstreamItem & { nodes?: UpstreamNodeBindingView[] }>({
    url: `/upstream/${uuid}`,
    method: "GET",
  });
}

/** 后端节点资源分页列表（全局资产，独立于上游） */
export function getUpstreamNodeList(params?: {
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
  /** 上行参数：名称模糊匹配，可选 */
  like_name?: string;
  /** 上行参数：地址模糊匹配，可选 */
  address?: string;
  /** 上行参数：状态（enabled/disabled），可选 */
  status?: string;
  /** 上行参数：在线状态（on/off），可选 */
  online?: string;
  /** 上行参数：节点协议（http/https/tcp/grpc），可选 */
  protocol?: string;
}) {
  return request<UpstreamNodeListResult>({
    url: "/upstream/nodes",
    method: "GET",
    params,
  });
}

/** 新增后端节点资源 */
export function addUpstreamNode(data: Omit<UpstreamNodeItem, "id" | "uuid">) {
  return request<{ uuid: string }>({
    url: "/upstream/nodes",
    method: "POST",
    data,
  });
}

/** 编辑后端节点资源（所有绑定该节点的上游同步生效） */
export function editUpstreamNode(
  uuid: string,
  data: Omit<UpstreamNodeItem, "id" | "uuid">,
) {
  return request<void>({
    url: `/upstream/nodes/${uuid}`,
    method: "PUT",
    data,
  });
}

/** 删除后端节点资源（被上游绑定时后端拒绝） */
export function deleteUpstreamNode(uuid: string) {
  return request<void>({
    url: `/upstream/nodes/${uuid}`,
    method: "DELETE",
  });
}

/** 单节点针对性检测：TCP 拨测并落库在线状态 */
export function checkUpstreamNode(uuid: string) {
  return request<UpstreamNodeCheckResult>({
    url: `/upstream/nodes/${uuid}/check`,
    method: "POST",
  });
}

/** 上游导入结果统计 */
export interface UpstreamImportResult {
  /** 文件中的上游组数 */
  total: number;
  /** 成功创建的组数 */
  created: number;
  /** 跳过数（同名上游已存在，仅上游导入会 >0） */
  skipped: number;
  /** 被回灌更新的节点数（同名节点按文件内容覆盖） */
  updated: number;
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

/** 导出全部后端节点为 CSV（浏览器直接下载） */
export async function exportUpstreamNodes() {
  const blob = await requestBlob({
    url: "/upstream/nodes/export",
    method: "GET",
    responseType: "blob",
  });
  saveCSV(blob, "gopanel-upstream-nodes.csv");
}

/** 下载后端节点导入模板 CSV（浏览器直接下载） */
export async function downloadUpstreamNodeTemplate() {
  const blob = await requestBlob({
    url: "/upstream/nodes/import_template",
    method: "GET",
    responseType: "blob",
  });
  saveCSV(blob, "gopanel-upstream-node-import-template.csv");
}

/** 批量导入后端节点（上传按模板填写的 CSV） */
export function importUpstreamNodes(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return request<UpstreamImportResult>({
    url: "/upstream/nodes/import",
    method: "POST",
    data: formData,
    requestOptions: { joinTime: false },
  });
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
