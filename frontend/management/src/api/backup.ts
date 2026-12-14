/**
 * 备份中心 API
 *
 * - 记录：GET/DELETE /backup/records、GET /backup/records/:id、POST :id/download（后台下载任务）
 * - 账号：GET/POST /backup/accounts、PUT/DELETE /backup/accounts/:id、测试连通性
 * - 计划：GET/POST /backup/plans、PUT/DELETE /backup/plans/:id、启停、立即执行
 * - 任务：GET /backup/targets、GET /backup/stats、POST /backup/backup、POST /backup/restore
 */

import { request } from "@/api/client";
import type { ListResult } from "@/types/common";
import type {
  AccountPayload,
  BackupCreatePayload,
  PlanPayload,
  RestorePayload,
} from "@/types/backup/request";
import type {
  BackupAccount,
  BackupPlan,
  BackupRecord,
  BackupRecordView,
  BackupStats,
  BackupTarget,
  TestResult,
} from "@/types/backup/response";

/** 记录分页查询参数 */
export interface RecordQuery {
  page?: number;
  size?: number;
  target_type?: string;
  status?: string;
  trigger?: string;
  account_id?: number;
  plan_id?: number;
  keyword?: string;
}

export function getBackupRecords(params: RecordQuery = {}) {
  return request<ListResult<BackupRecordView>>({
    url: "/backup/records",
    method: "GET",
    params,
  });
}

export function getBackupRecordDetail(id: number) {
  return request<BackupRecord>({
    url: `/backup/records/${id}`,
    method: "GET",
  });
}

export function deleteBackupRecord(id: number) {
  return request<void>({ url: `/backup/records/${id}`, method: "DELETE" });
}

/** 创建备份包下载后台任务：远端账号的包先由任务拉回本地，
 * 任务成功后凭票据下载（返回 task_id 供进度跟踪） */
export function createRecordDownloadTask(id: number) {
  return request<{ task_id: string }>({
    url: `/backup/records/${id}/download`,
    method: "POST",
  });
}

export function getBackupAccounts() {
  return request<BackupAccount[]>({ url: "/backup/accounts", method: "GET" });
}

export function createBackupAccount(data: AccountPayload) {
  return request<BackupAccount>({
    url: "/backup/accounts",
    method: "POST",
    data,
  });
}

export function updateBackupAccount(id: number, data: AccountPayload) {
  return request<void>({
    url: `/backup/accounts/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteBackupAccount(id: number) {
  return request<void>({
    url: `/backup/accounts/${id}`,
    method: "DELETE",
  });
}

export function enableAccountSwitch(id: number, enabled: boolean) {
  return request<void>({
    url: `/backup/accounts/${id}`,
    method: "PUT",
    data: { enabled },
  });
}

export function testBackupAccount(id: number) {
  return request<TestResult>({
    url: `/backup/accounts/${id}/test`,
    method: "POST",
  });
}

export function testBackupAccountForm(data: AccountPayload) {
  return request<TestResult>({
    url: "/backup/accounts/test",
    method: "POST",
    data,
  });
}

export function getBackupPlans() {
  return request<BackupPlan[]>({ url: "/backup/plans", method: "GET" });
}

export function createBackupPlan(data: PlanPayload) {
  return request<BackupPlan>({ url: "/backup/plans", method: "POST", data });
}

export function updateBackupPlan(id: number, data: PlanPayload) {
  return request<void>({ url: `/backup/plans/${id}`, method: "PUT", data });
}

export function deleteBackupPlan(id: number) {
  return request<void>({ url: `/backup/plans/${id}`, method: "DELETE" });
}

export function enableBackupPlan(id: number, enabled: boolean) {
  return request<void>({
    url: `/backup/plans/${id}/enable`,
    method: "POST",
    data: { enabled },
  });
}

export function runBackupPlan(id: number) {
  return request<void>({ url: `/backup/plans/${id}/run`, method: "POST" });
}

export function getBackupTargets(target: "app" | "database" | "directory") {
  return request<BackupTarget[]>({
    url: "/backup/targets",
    method: "GET",
    params: { target },
  });
}

export function getBackupStats() {
  return request<BackupStats>({ url: "/backup/stats", method: "GET" });
}

export function createBackupTask(data: BackupCreatePayload) {
  return request<{ task_id: string }>({
    url: "/backup/backup",
    method: "POST",
    data,
  });
}

export function createRestoreTask(data: RestorePayload) {
  return request<{ task_id: string }>({
    url: "/backup/restore",
    method: "POST",
    data,
  });
}
