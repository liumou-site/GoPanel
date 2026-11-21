/** 宿主机运行环境与实时性能指标 API（后台仪表盘使用） */

import { request, streamWsUrl } from "@/api/client";
import type { PortQuery } from "@/types/system/request";
import type {
  HostEnvironment,
  HostOverview,
  PanelRuntime,
  PortOverview,
  SystemCheckNodeSummary,
  JournalConfig,
  SystemCheckReport,
} from "@/types/system/response";

export function getHostEnvironment() {
  return request<HostEnvironment>({
    url: "/system/environment",
    method: "GET",
  });
}

export function getHostOverview(nodeUuid = "") {
  return request<HostOverview>({
    url: nodeUuid ? `/node/${nodeUuid}/system/overview` : "/system/overview",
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
export function createHostMetricsTicket(nodeUuid = "") {
  return request<HostMetricsTicket>({
    url: nodeUuid
      ? `/node/${nodeUuid}/system/metrics_ticket`
      : "/system/metrics_ticket",
    method: "POST",
  });
}

/**
 * 实时指标流 WebSocket 地址（含节点前缀与票据）。
 *
 * 选中远程节点时自动带 /node/<uuid> 前缀：主节点网关把 Upgrade 透传到
 * 子节点 agent（X-Node-Token 由网关附加），票据由目标节点签发与核销；
 * 本机时保持原直连路径。
 */
export function hostMetricsStreamUrl(ticket: string, nodeUuid = ""): string {
  return `${streamWsUrl("/system/metrics_stream", nodeUuid)}?ticket=${encodeURIComponent(ticket)}`;
}

/**
 * 主程序运行信息流 WebSocket 地址（含节点前缀与票据）。
 * nodeUuid 非空时恒定指向该节点（监控抽屉查看任意节点），否则跟随当前选中。
 */
export function panelRuntimeStreamUrl(ticket: string, nodeUuid = ""): string {
  return `${streamWsUrl("/system/panel_stream", nodeUuid)}?ticket=${encodeURIComponent(ticket)}`;
}

export function getHostPorts(params: PortQuery = {}) {
  return request<PortOverview>({
    url: "/system/ports",
    method: "GET",
    params,
  });
}

/**
 * 主程序运行信息（面板进程自身；选中节点时为该节点的面板进程）。
 *
 * 与票据 / WS 地址同一取舍：nodeUuid 非空时 URL 直接写全节点前缀，不依赖
 * 全局节点改写——显式指定节点与「当前选中节点」是两件事，混用会让兜底轮询
 * 打到另一台机器上。
 */
export function getPanelRuntime(nodeUuid = "") {
  return request<PanelRuntime>({
    url: nodeUuid ? `/node/${nodeUuid}/system/panel` : "/system/panel",
    method: "GET",
  });
}

/** 宿主机体检结果（读服务端 30 秒缓存） */
export function getSystemCheck() {
  return request<SystemCheckReport>({
    url: "/system/check",
    method: "GET",
  });
}

/** 宿主机体检（忽略缓存重新采集） */
export function recheckSystem() {
  return request<SystemCheckReport>({
    url: "/system/check",
    method: "POST",
  });
}

/** 读取 journald 日志上限的当前生效配置与占用（体检页「去配置」弹窗预填用） */
export function getJournalConfig() {
  return request<JournalConfig>({
    url: "/system/check/config/journal",
    method: "GET",
  });
}

/**
 * 保存 journald 日志上限并生效。
 *
 * 写入 /etc/systemd/journald.conf.d/gopanel.conf（drop-in，不改发行版主配置），
 * 可选先按新上限清理历史日志（vacuum），再重启 systemd-journald。
 */
export function saveJournalConfig(data: {
  system_max_use: string;
  system_keep_free?: string;
  vacuum?: boolean;
}) {
  return request<void>({
    url: "/system/check/config/journal",
    method: "POST",
    data,
    timeout: 60000,
  });
}

/**
 * 多节点体检总览（本机 + 全部在线受管节点）。
 *
 * 由主节点并发采集各节点自己的 /system/check 后汇总：单节点不可达只让该行带
 * 失败原因，不影响其余节点。属于资源域（/system），切节点时同样经反代取值，
 * 但本接口本身表达的是「横向总览」，页面在多节点形态下固定直连本机取全局。
 */
export function getSystemCheckNodes() {
  return request<SystemCheckNodeSummary>({
    url: "/system/check/nodes",
    method: "GET",
  });
}
