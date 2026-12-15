/**
 * 自动更新检查 API
 *
 * 对应后端 backend/handler/upgrade.go：
 * - 版本检测仅走 CNB 平台 Releases 接口：默认站点侧接口（公开仓库无需认证，
 *   含发布说明与附件时间），私有仓库退回带 GOPANEL_UPGRADE_TOKEN 的 OpenAPI
 * - 更新方式由后端按部署形态判定：
 *   binary（下载升级包后重启替换）/ docker（拉取新镜像）/ manual（手动下载）
 */

import { request } from "@/api/client";
import type {
  AboutInfo,
  RollbackStatus,
  UpgradeAutoSettings,
  UpgradeChannelResult,
  UpgradeInfo,
  UpgradePreview,
  UpgradeProgressResult,
  UpgradeRecordListResult,
} from "@/types/upgrade/response";

export function checkUpgrade() {
  return request<UpgradeInfo>({
    url: "/upgrade/check",
    method: "GET",
    // 检查更新会走外网请求，给足超时时间
    timeout: 30000,
  });
}

/**
 * 升级预览（GET /upgrade/preview）：一键更新前的确认步骤。
 *
 * 相比 check 额外带回目标 tag 的发布时间、新旧版本对比与落盘分区空间，
 * 并会探测升级包体积（多一次外网请求），因此只在打开升级弹窗时调用。
 */
export function getUpgradePreview() {
  return request<UpgradePreview>({
    url: "/upgrade/preview",
    method: "GET",
    timeout: 30000,
  });
}

/** 查询当前更新通道（stable 稳定版 / dev 开发版） */
export function getUpgradeChannel() {
  return request<UpgradeChannelResult>({
    url: "/upgrade/channel",
    method: "GET",
  });
}

/** 查询闲时自动更新设置（启用开关 + 检测时间窗；更新通道复用全局通道设置） */
export function getUpgradeAutoSettings() {
  return request<UpgradeAutoSettings>({
    url: "/upgrade/auto",
    method: "GET",
  });
}

/**
 * 保存闲时自动更新设置（保存后后端立即按新配置执行一轮检测）。
 *
 * 窗口为 HH:MM 字符串，终点早于起点表示跨午夜窗口；
 * 非法格式由后端归一化回退默认窗口（00:00-06:00）。
 */
export function saveUpgradeAutoSettings(params: {
  enabled: boolean;
  window_start: string;
  window_end: string;
}) {
  return request<UpgradeAutoSettings>({
    url: "/upgrade/auto",
    method: "POST",
    data: params,
  });
}

/** 升级记录分页查询参数（过滤项留空表示不过滤） */
export interface UpgradeRecordQuery {
  page?: number;
  size?: number;
  /** 更新通道 stable / dev */
  channel?: string;
  /** 动作 download / apply / rollback / watch_rollback */
  action?: string;
  /** 来源 manual / auto / cli / node / watchdog */
  source?: string;
}

/** 升级记录分页列表（GET /upgrade/records，按时间倒序） */
export function getUpgradeRecords(params: UpgradeRecordQuery = {}) {
  return request<UpgradeRecordListResult>({
    url: "/upgrade/records",
    method: "GET",
    params,
  });
}

/** 切换更新通道（持久化到面板配置目录，切换后重新检查更新即按新通道检测） */
export function setUpgradeChannel(channel: string) {
  return request<UpgradeChannelResult>({
    url: "/upgrade/channel",
    method: "POST",
    data: { channel },
  });
}

export function ignoreUpgradeVersion(version: string) {
  return request<{ version: string; ignored: string[] }>({
    url: "/upgrade/ignore",
    method: "POST",
    data: { version },
  });
}

export function unignoreUpgradeVersion(version = "") {
  return request<{ version: string; ignored: string[] }>({
    url: "/upgrade/unignore",
    method: "POST",
    data: { version },
  });
}

export function downloadUpgrade(url = "") {
  return request<{ url: string }>({
    url: "/upgrade/download",
    method: "POST",
    data: { url },
  });
}

export function restartUpgrade() {
  return request<{ restart: boolean; message: string; login_url?: string }>({
    url: "/upgrade/restart",
    method: "POST",
  });
}

/** 重启面板服务（系统设置入口；无需待生效升级包，confirm 必须为「重启」作二次确认） */
export function restartPanelService() {
  return request<{ restart: boolean; message: string; login_url?: string }>({
    url: "/upgrade/service_restart",
    method: "POST",
    params: { confirm: "重启" },
  });
}

export function getUpgradeProgress() {
  return request<UpgradeProgressResult>({
    url: "/upgrade/progress",
    method: "GET",
  });
}

export function getAboutInfo() {
  return request<AboutInfo>({
    url: "/upgrade/about",
    method: "GET",
  });
}

/**
 * 手动上传升级包（POST /upgrade/upload）。
 *
 * 上传内容与在线下载的发布附件一致（.tar.gz 压缩包，包内为同名裸二进制），
 * 后端解包做 ELF 校验后落盘为待替换升级包，重启面板后生效。
 *
 * 可选随表单提交 `checksum`（SHA256SUMS 文本）：上传这条路取不到发布目录里的
 * 汇总文件，由调用方显式提供即可校验附件本体；不提供则只校验包内二进制格式，
 * 返回的 `verified` 会是 false。
 */
export function uploadUpgradePackage(formData: FormData) {
  return request<{
    path: string;
    size: number;
    sha256: string;
    message: string;
    /** 本次是否比对过提供的 SHA256SUMS */
    verified: boolean;
  }>({
    url: "/upgrade/upload",
    method: "POST",
    data: formData,
    timeout: 300000,
    requestOptions: { joinTime: false },
  });
}

/** 回滚到上一版本（当前程序与升级备份互换并重启，可反复执行切回） */

export function getRollbackStatus() {
  return request<RollbackStatus>({ url: "/upgrade/rollback", method: "GET" });
}

export function rollbackUpgrade() {
  return request<{ restart: boolean; message: string; login_url?: string }>({
    url: "/upgrade/rollback",
    method: "POST",
  });
}
