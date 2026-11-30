/** 任务中心 API，对应后端 /tasks 路由 */

import { request } from "@/api/client";
import type { TaskItem, TaskListResult } from "@/types/task/response";

export function getTaskList(params: {
  /** 任务分组（app / upgrade），可选 */
  type?: string;
  /** 状态筛选（running / success / failed / canceled），可选 */
  status?: string;
  /** 任务名关键字，可选 */
  keyword?: string;
  page?: number;
  size?: number;
}) {
  return request<TaskListResult>({
    url: "/tasks",
    method: "GET",
    params,
  });
}

/** 任务详情（含过程日志；安装中前端轮询此接口展示实时进度） */
export function getTaskDetail(id: string) {
  return request<TaskItem>({
    url: `/tasks/${id}`,
    method: "GET",
  });
}

/**
 * 任务日志（只回日志文本，供运行中高频轮询）。
 *
 * 与 getTaskDetail 分开：详情接口要读任务状态与摘要，本接口只读任务日志文件
 * （<任务ID>_<类型>.task）—— 拉取超大镜像 / 解包大归档时，
 * 直接读文件实时渲染进度即可，不必等任务结束。
 */
export function getTaskLogs(id: string, offset?: number) {
  return request<{
    logs: string;
    offset: number;
    size: number;
    reset: boolean;
  }>({
    url: `/tasks/${id}/logs`,
    method: "GET",
    params: offset === undefined ? undefined : { offset },
  });
}

/** 取消运行中的任务（温和取消：当前步骤执行完才停） */
export function cancelTask(id: string) {
  return request<void>({
    url: `/tasks/${id}/cancel`,
    method: "POST",
  });
}

/**
 * 强制终止运行中的任务：立即结束正在执行的外部命令（拉镜像 / compose），
 * 不等待当前步骤跑完。仅对 openForceStop 的无害任务（安装类等）可用，
 * 其余任务后端返回 400。
 */
export function forceStopTask(id: string) {
  return request<void>({
    url: `/tasks/${id}/force-stop`,
    method: "POST",
  });
}

/** 删除已结束的任务记录 */
export function deleteTask(id: string) {
  return request<void>({
    url: `/tasks/${id}`,
    method: "DELETE",
  });
}

/** 运行中的任务数（角标） */
export function getRunningTaskCount() {
  return request<{ count: number }>({
    url: "/tasks/running-count",
    method: "GET",
  });
}
