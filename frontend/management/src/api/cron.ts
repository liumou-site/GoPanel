/**
 * 系统定时任务管理 API
 *
 * - 列表：GET /cron/list
 * - 新增：POST /cron/job
 * - 更新：PUT /cron/job?id=
 * - 启停：POST /cron/job/toggle?id=
 * - 删除：DELETE /cron/job?id=
 */

import { request } from "@/api/client";
import type { CronJob, CronListResult } from "@/types/cron/response";

export interface CronJobPayload {
  type?: string;
  /** user 型=用户名；cron_d 型=文件名 */
  target?: string;
  user?: string;
  schedule: string;
  command: string;
  remark?: string;
  enabled?: boolean;
}

export function getCronList(
  params: {
    type?: string;
    user?: string;
    enabled?: string;
    keyword?: string;
  } = {},
) {
  return request<CronListResult>({ url: "/cron/list", method: "GET", params });
}

export function createCronJob(data: CronJobPayload) {
  return request<CronJob>({ url: "/cron/job", method: "POST", data });
}

export function updateCronJob(id: string, data: CronJobPayload) {
  return request<CronJob>({
    url: "/cron/job",
    method: "PUT",
    params: { id },
    data,
  });
}

export function toggleCronJob(id: string, enabled: boolean) {
  return request<CronJob>({
    url: "/cron/job/toggle",
    method: "POST",
    params: { id },
    data: { enabled },
  });
}

export function deleteCronJob(id: string) {
  return request<void>({ url: "/cron/job", method: "DELETE", params: { id } });
}
