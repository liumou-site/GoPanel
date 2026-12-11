/** 病毒扫描（ClamAV）API，对应后端 /virus REST 路由 */

import { request } from "@/api/client";
import type { ListResult } from "@/types/common";
import type {
  VirusFindingItem,
  VirusQuarantineItem,
  VirusScanDetail,
  VirusScanItem,
  VirusSettings,
  VirusStartResult,
  VirusStatus,
} from "@/types/manager/virus";

/** 引擎状态与概览 */
export function getVirusStatus() {
  return request<VirusStatus>({ url: "/virus/status", method: "GET" });
}

/** 读取扫描设置 */
export function getVirusSettings() {
  return request<VirusSettings>({ url: "/virus/settings", method: "GET" });
}

/** 保存扫描设置（未提供的字段保持原值） */
export function saveVirusSettings(data: Partial<VirusSettings>) {
  return request<VirusSettings>({
    url: "/virus/settings",
    method: "PUT",
    data,
  });
}

/** 发起扫描（异步任务） */
export function startVirusScan(data: { path: string; quarantine?: string }) {
  return request<VirusStartResult>({
    url: "/virus/scan",
    method: "POST",
    data,
  });
}

/** 扫描记录分页 */
export function getVirusScans(params: {
  page: number;
  size: number;
  status?: string;
  source?: string;
  keyword?: string;
}) {
  return request<ListResult<VirusScanItem>>({
    url: "/virus/scans",
    method: "GET",
    params,
  });
}

/** 扫描详情（记录 + 命中） */
export function getVirusScanDetail(id: number) {
  return request<VirusScanDetail>({ url: `/virus/scans/${id}`, method: "GET" });
}

/** 命中记录分页 */
export function getVirusFindings(params: {
  page: number;
  size: number;
  scan_id?: number;
  keyword?: string;
}) {
  return request<ListResult<VirusFindingItem>>({
    url: "/virus/findings",
    method: "GET",
    params,
  });
}

/** 隔离区分页 */
export function getVirusQuarantine(params: {
  page: number;
  size: number;
  status?: string;
  keyword?: string;
}) {
  return request<ListResult<VirusQuarantineItem>>({
    url: "/virus/quarantine",
    method: "GET",
    params,
  });
}

/** 还原隔离文件 */
export function restoreVirusQuarantine(id: number) {
  return request<{ restored: boolean }>({
    url: `/virus/quarantine/${id}/restore`,
    method: "POST",
  });
}

/** 从隔离区删除文件 */
export function deleteVirusQuarantine(id: number) {
  return request<{ deleted: boolean }>({
    url: `/virus/quarantine/${id}`,
    method: "DELETE",
  });
}

/** 在线更新病毒库（异步任务） */
export function updateVirusDefs() {
  return request<{ task_id: string }>({
    url: "/virus/defs/update",
    method: "POST",
  });
}

/** 导入离线病毒库（.cvd / .cld） */
export function uploadVirusDefs(file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<{ saved: boolean }>({
    url: "/virus/defs/upload",
    method: "POST",
    data: form,
    timeout: 300000,
  });
}
