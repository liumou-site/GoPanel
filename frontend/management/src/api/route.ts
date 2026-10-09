/** 系统路由管理 API（内核路由表 / 策略路由读写，经 iproute2） */

import { request } from "@/api/client";
import type {
  RouteCreateParams,
  RouteDeleteParams,
  RoutePolicyCreateParams,
  RoutePolicyDeleteParams,
} from "@/types/route/request";
import type {
  RouteDeviceListResult,
  RouteListResult,
  RoutePolicyListResult,
  RouteStatus,
} from "@/types/route/response";

/** 环境与权限状态（含网卡清单） */
export function getRouteStatus() {
  return request<RouteStatus>({
    url: "/route/status",
    method: "GET",
  });
}

/** 路由表（可按地址族与表过滤） */
export function getRouteList(params: { family?: string; table?: string } = {}) {
  return request<RouteListResult>({
    url: "/route/list",
    method: "GET",
    params,
  });
}

/** 策略路由列表 */
export function getRoutePolicies(params: { family?: string } = {}) {
  return request<RoutePolicyListResult>({
    url: "/route/policies",
    method: "GET",
    params,
  });
}

/** 网卡清单 */
export function getRouteDevices() {
  return request<RouteDeviceListResult>({
    url: "/route/devices",
    method: "GET",
  });
}

/** 新增静态路由 */
export function addRouteRule(data: RouteCreateParams) {
  return request<void>({
    url: "/route/rules",
    method: "POST",
    data,
  });
}

/** 删除静态路由 */
export function deleteRouteRule(data: RouteDeleteParams) {
  return request<void>({
    url: "/route/rules",
    method: "DELETE",
    data,
  });
}

/** 新增策略路由 */
export function addRoutePolicy(data: RoutePolicyCreateParams) {
  return request<void>({
    url: "/route/policies",
    method: "POST",
    data,
  });
}

/** 删除策略路由 */
export function deleteRoutePolicy(data: RoutePolicyDeleteParams) {
  return request<void>({
    url: "/route/policies",
    method: "DELETE",
    data,
  });
}
