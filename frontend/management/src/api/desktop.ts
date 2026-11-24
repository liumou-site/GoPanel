/**
 * 宿主机远程桌面 API
 *
 * 与宿主机终端同构的三段式：
 * - GET  /desktop/status  环境自检（桌面 / x11vnc / guacd / 运行环境）
 * - GET  /desktop/access  准入信息（复用 [terminal] allow_ips，结构与 terminals 一致）
 * - POST /desktop/ticket  签发一次性票据（60 秒有效）
 * - WS   /desktop/ws      凭票据建连（完整地址由页面拼接，见 views/Desktop/useGuacamole.ts）
 */

import { request, requestBlob } from "./client";
import type { SSHTerminalAccess } from "@/types/ssh/terminal";
import type {
  DesktopConfig,
  DesktopConfigUpdate,
  DesktopStatus,
  DesktopTicket,
  DesktopSetupPlan,
  DesktopSetupRequest,
  DesktopSetupResult,
} from "@/types/desktop/response";

/** 读取远程桌面环境自检结果 */
export function getDesktopStatus() {
  return request<DesktopStatus>({
    url: "/desktop/status",
    method: "GET",
  });
}

/** 读取远程桌面准入信息（与宿主机终端共用同一份白名单） */
export function fetchDesktopAccess() {
  return request<SSHTerminalAccess>({
    url: "/desktop/access",
    method: "GET",
  });
}

/** 签发一次性桌面连接票据 */
export function createDesktopTicket() {
  return request<DesktopTicket>({
    url: "/desktop/ticket",
    method: "POST",
  });
}

/** 读取远程桌面连接参数（采集地址 / guacd 地址 / 自动拉起等） */
export function getDesktopConfig() {
  return request<DesktopConfig>({
    url: "/desktop/config",
    method: "GET",
  });
}

/** 保存远程桌面连接参数（写入 config.toml 的 [desktop] 段并热应用） */
export function saveDesktopConfig(data: DesktopConfigUpdate) {
  return request<DesktopConfig>({
    url: "/desktop/config",
    method: "POST",
    data,
  });
}

/** 重置 VNC 口令为随机值并重启 x11vnc */
export function resetDesktopVncPassword() {
  return request<DesktopConfig>({
    url: "/desktop/reset-vnc-password",
    method: "POST",
  });
}

/** 读取一键快捷配置预检计划（确认弹窗展示用） */
export function getDesktopSetupPlan() {
  return request<DesktopSetupPlan>({
    url: "/desktop/setup/plan",
    method: "GET",
  });
}

/** 创建一键快捷配置后台任务（返回任务 ID，交给 TaskProgress 轮询） */
export function createDesktopSetupTask(data?: DesktopSetupRequest) {
  return request<DesktopSetupResult>({
    url: "/desktop/setup",
    method: "POST",
    data: data ?? {},
  });
}

/** 下载桌面适配脚本（kind：x11 / wayland），脚本随二进制嵌入，离线环境从面板取 */
export function downloadDesktopSetupScript(kind: "x11" | "wayland") {
  return requestBlob({
    url: `/desktop/setup/script/${kind}`,
    method: "GET",
  });
}
