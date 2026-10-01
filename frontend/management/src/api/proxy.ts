/** 反向代理 API，对应后端 /proxy REST 路由 */

import { request } from "@/api/client";
import type {
  ProxyBindItem,
  ProxyFormData,
} from "@/types/manager/network/request";
import type {
  ProxyApplyAllResult,
  ProxyApplyResult,
  ProxyConfigPreview,
  ProxyDetailResult,
  ProxyListResult,
  ProxyServerStatusResult,
  WebServerTarget,
} from "@/types/manager/network/response";

export function getProxyList(params: {
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
  /** 上行参数：站点名，可选 */
  name?: string;
  /** 上行参数：类型，可选 */
  type?: string;
  /** 上行参数：状态，可选 */
  status?: string;
  /** 上行参数：站点名模糊匹配，可选 */
  like_name?: string;
  /** 上行参数：域名模糊匹配，可选 */
  like_domain?: string;
}) {
  return request<ProxyListResult>({
    url: "/proxy",
    method: "GET",
    params,
  });
}

export function getProxyDetail(id: number) {
  return request<ProxyDetailResult>({
    url: `/proxy/${id}`,
    method: "GET",
  });
}

/** 网站服务（nginx / caddy）状态与默认服务 */
export function getProxyServerStatus() {
  return request<ProxyServerStatusResult>({
    url: "/proxy/server-status",
    method: "GET",
  });
}

/** 设置默认网站服务（server 为空表示恢复自动检测） */
export function setProxyServerDefault(server: string) {
  return request<ProxyServerStatusResult>({
    url: "/proxy/server-default",
    method: "POST",
    data: { server },
  });
}

/** 按类型获取网站配置（预览/导出） */
export function getProxyConfig(id: number, type: string) {
  return request<ProxyConfigPreview>({
    url: `/proxy/${id}/config`,
    method: "GET",
    params: { type },
  });
}

/** 按提交的站点字段与上游绑定预览配置（未落库，表单预览步骤用） */
export function previewProxyConfig(
  payload: ProxyFormData & { upstreams?: ProxyBindItem[] },
  type: string,
) {
  return request<ProxyConfigPreview>({
    url: "/proxy/preview",
    method: "POST",
    params: { type },
    data: payload,
  });
}

export function addProxy(
  data: ProxyFormData & { upstreams?: ProxyBindItem[] },
) {
  return request<{ id: number }>({
    url: "/proxy",
    method: "POST",
    data,
  });
}

export function editProxy(
  id: number,
  data: ProxyFormData & { upstreams?: ProxyBindItem[] },
) {
  return request<void>({
    url: `/proxy/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteProxy(id: number) {
  return request<void>({
    url: `/proxy/${id}`,
    method: "DELETE",
  });
}

/** 站点配置可落盘的目标服务列表（宿主机 / 容器两种形态） */
export function getProxyTargets() {
  return request<WebServerTarget[]>({
    url: "/proxy/targets",
    method: "GET",
  });
}

/** 将单个站点配置落盘到目标服务（写入 → 检查失败回滚 → 重载） */
export function applyProxySite(id: number, target: string) {
  return request<ProxyApplyResult>({
    url: `/proxy/${id}/apply`,
    method: "POST",
    data: { target },
  });
}

/** 将数据库中全部站点配置落盘到目标服务（整体一次检查 + 重载） */
export function applyAllProxySites(target: string) {
  return request<ProxyApplyAllResult>({
    url: "/proxy/apply-all",
    method: "POST",
    data: { target },
    timeout: 120000,
  });
}
