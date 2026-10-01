/** 宿主机运行环境与实时性能指标 API（后台仪表盘使用） */

import { request } from "@/api/client";
import type { PortQuery } from "@/types/system/request";
import type {
  HostEnvironment,
  HostMetrics,
  HostOverview,
  PortOverview,
} from "@/types/system/response";

export function getHostEnvironment() {
  return request<HostEnvironment>({
    url: "/system/environment",
    method: "GET",
  });
}

export function getHostMetrics() {
  return request<HostMetrics>({
    url: "/system/metrics",
    method: "GET",
  });
}

export function getHostOverview() {
  return request<HostOverview>({
    url: "/system/overview",
    method: "GET",
  });
}

export function getHostPorts(params: PortQuery = {}) {
  return request<PortOverview>({
    url: "/system/ports",
    method: "GET",
    params,
  });
}
