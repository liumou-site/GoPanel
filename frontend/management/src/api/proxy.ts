/** 反向代理 API，对应后端 /proxy REST 路由 */

import { request } from "@/api/client";
import type { ProxyFormData } from "@/types/manager/network/request";
import type {
  ProxyCapabilitiesResult,
  ProxyConfigPreview,
  ProxyDetailResult,
  ProxyGatewayDetail,
  ProxyItem,
  ProxyListResult,
  ProxyServerStatusResult,
  ProxySiteSyncResult,
  WebServerTarget,
} from "@/types/manager/network/proxy";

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
  /** 上行参数：落盘目标键精确匹配（如 caddy@native），按安装服务筛选站点 */
  deploy_target?: string;
}) {
  return request<ProxyListResult>({
    url: "/proxy",
    method: "GET",
    params,
  });
}

/**
 * 指定节点的网站列表（综合视图聚合用）。
 * nodeUuid 为空表示本机；否则显式走 /node/<uuid>/proxy（不经全局节点改写）。
 */
export function getProxyListAt(
  nodeUuid: string,
  params: {
    page?: number;
    size?: number;
    like_name?: string;
    type?: string;
    status?: string;
    like_domain?: string;
    deploy_target?: string;
  },
) {
  return request<ProxyListResult>({
    url: nodeUuid ? `/node/${nodeUuid}/proxy` : "/proxy",
    method: "GET",
    params,
  });
}

export function getProxyDetail(uuid: string) {
  return request<ProxyDetailResult>({
    url: `/proxy/${uuid}`,
    method: "GET",
  });
}

/** 网站当前 Web 网关服务详情（版本、进程、CPU / 内存 / 连接数） */
export function getProxyGatewayDetail(uuid: string) {
  return request<ProxyGatewayDetail>({
    url: `/proxy/${uuid}/gateway`,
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

/** 按类型获取网站配置（预览/导出）；带 deploy_target 时按真实目标渲染 */
export function getProxyConfig(
  uuid: string,
  type: string,
  deployTarget?: string,
) {
  return request<ProxyConfigPreview>({
    url: `/proxy/${uuid}/config`,
    method: "GET",
    params: { type, ...(deployTarget ? { deploy_target: deployTarget } : {}) },
  });
}

/** 按提交的站点字段预览配置（未落库，表单预览步骤用；站点经 upstream_uuid 直挂上游） */
export function previewProxyConfig(
  payload: ProxyFormData,
  type: string,
  deployTarget?: string,
) {
  return request<ProxyConfigPreview>({
    url: "/proxy/preview",
    method: "POST",
    params: { type, ...(deployTarget ? { deploy_target: deployTarget } : {}) },
    data: payload,
  });
}

export function addProxy(data: ProxyFormData) {
  return request<{ uuid: string }>({
    url: "/proxy",
    method: "POST",
    data,
  });
}

export function editProxy(uuid: string, data: ProxyFormData) {
  return request<void>({
    url: `/proxy/${uuid}`,
    method: "PUT",
    data,
  });
}

export function deleteProxy(uuid: string) {
  return request<void>({
    url: `/proxy/${uuid}`,
    method: "DELETE",
  });
}

/** 站点可部署的目标服务列表（宿主机 / 容器两种形态） */
export function getProxyTargets() {
  return request<WebServerTarget[]>({
    url: "/proxy/targets",
    method: "GET",
  });
}

/** 按部署目标引擎 + 站点类型获取可用高级能力清单（不支持的能力不下发，前端隐藏） */
export function getProxyCapabilities(deployTarget: string, type: string) {
  return request<ProxyCapabilitiesResult>({
    url: "/proxy/capabilities",
    method: "GET",
    params: { deploy_target: deployTarget, type },
  });
}

/** 扫描已安装 Web 服务的站点片段并同步到站点库（外部站点自动纳管） */
export function scanProxySites() {
  return request<ProxySiteSyncResult>({
    url: "/proxy/scan",
    method: "POST",
  });
}

/** 启用 / 停用站点（停用 = 配置文件改名 .disabled 并重载） */
export function toggleProxySite(uuid: string, active: boolean) {
  return request<ProxyItem>({
    url: `/proxy/${uuid}/toggle`,
    method: "POST",
    data: { active },
  });
}
