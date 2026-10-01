/** 多主机节点管理 API，对应后端 /hostnode REST 路由 */

import { request } from "@/api/client";
import type { HostNodeFormData } from "@/types/host/request";
import type { HostNodeListResult } from "@/types/host/response";

export function getHostNodeList(params: {
  page?: number;
  size?: number;
  /** 节点名称模糊匹配 */
  name?: string;
  /** 在线状态：online / offline / unknown */
  status?: string;
}) {
  return request<HostNodeListResult>({
    url: "/hostnode",
    method: "GET",
    params,
  });
}

export function addHostNode(data: HostNodeFormData) {
  return request<{ id: number }>({
    url: "/hostnode",
    method: "POST",
    data,
  });
}

export function editHostNode(id: number, data: HostNodeFormData) {
  return request<void>({
    url: `/hostnode/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteHostNode(id: number) {
  return request<void>({
    url: `/hostnode/${id}`,
    method: "DELETE",
  });
}

export function checkHostNode(id: number) {
  return request<{ status: string }>({
    url: `/hostnode/${id}/check`,
    method: "POST",
  });
}

export function pushHostNodeConfig(
  id: number,
  data: {
    /** 上行参数：配置类型 */
    type: string;
    /** 上行参数：配置名 */
    name: string;
    /** 上行参数：配置内容 */
    content: string;
  },
) {
  return request<void>({
    url: `/hostnode/${id}/push`,
    method: "POST",
    data,
  });
}
