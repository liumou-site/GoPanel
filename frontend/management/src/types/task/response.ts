/** 任务中心类型（对应后端 /tasks 路由与 internal/model/task） */

import type { ListResult } from "@/types/common";

export type TaskStatus = "running" | "success" | "failed" | "canceled";

/** 任务条目 */
export interface TaskItem {
  /** 任务 ID（UUID） */
  id: string;
  /** 任务分组：app / upgrade / certificate */
  type: string;
  /** 操作：install / upgrade / issue / renew / … */
  operate: string;
  /** 关联资源 UUID */
  resource_uuid: string;
  /** 显示名，如「安装 [nginx]」 */
  name: string;
  /** 状态：running / success / failed / canceled */
  status: TaskStatus;
  /** 当前步骤名 */
  current_step: string;
  /** 进度 0-100 */
  progress: number;
  /** 成功摘要（如「证书 example.com 已生效，有效期至 2027-01-02」） */
  result?: string;
  /** 失败原因 */
  error_msg: string;
  /** 过程日志（详情接口返回；列表为空） */
  logs?: string;
  /**
   * 任务执行过的完整命令（每行一条，按执行顺序）。
   * 详情接口返回；列表接口为空 —— 与日志同理，避免把大字段塞进列表。
   */
  commands?: string;
  /** 创建时间（Unix 秒） */
  created: number;
  /** 最近更新（Unix 秒） */
  updated: number;
  /**
   * 服务器当前时间（Unix 秒，仅查询接口返回）。
   * 前端按服务端时钟校准「已耗时」，避免浏览器与服务端时钟偏差导致耗时失准。
   */
  server_time?: number;
  /** 是否允许强制终止（安装类等无害任务为 true；面板升级等为 false） */
  force_stop: boolean;
  /** 任务产物的过期时间（Unix 秒；无产物 / 已清理时缺省） */
  artifact_expires_at?: number;
}

export type TaskListResult = ListResult<TaskItem>;
