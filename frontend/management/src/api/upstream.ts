/** 上游资产 API，对应后端 /upstream REST 路由 */

import { request } from "@/api/client";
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
