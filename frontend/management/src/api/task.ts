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

/** 取消运行中的任务（在步骤边界生效） */
export function cancelTask(id: string) {
  return request<void>({
    url: `/tasks/${id}/cancel`,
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
