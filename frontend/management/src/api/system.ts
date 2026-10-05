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

/** 实时指标流票据 */
export interface HostMetricsTicket {
  /** 一次性连接票据（60 秒有效） */
  ticket: string;
  /** 票据过期时间（Unix 秒） */
  expires_at: number;
  /** 服务端默认推送间隔（毫秒） */
  interval_ms: number;
}

/**
 * 签发实时指标流一次性票据。
 *
 * 浏览器 WebSocket 无法携带 Authorization 头，故先经登录态接口取票据，
 * 再凭票据连接 `/api/system/metrics_stream`。
 */
export function createHostMetricsTicket() {
  return request<HostMetricsTicket>({
    url: "/system/metrics_ticket",
    method: "POST",
  });
}

/** 实时指标流 WebSocket 地址（含安全入口前缀与票据） */
export function hostMetricsStreamUrl(ticket: string): string {
  const proto = location.protocol === "https:" ? "wss" : "ws";
  const base = import.meta.env.BASE_URL || "/";
  return `${proto}://${location.host}${base}api/system/metrics_stream?ticket=${encodeURIComponent(ticket)}`;
}

export function getHostPorts(params: PortQuery = {}) {
  return request<PortOverview>({
    url: "/system/ports",
    method: "GET",
    params,
  });
}
