/** 任务中心展示件：任务状态标签、任务类型展示名 */

import { Tag } from "antd";
import type { TaskStatus } from "@/types/task/response";

/** 状态元数据 */
export const STATUS_META: Record<TaskStatus, { color: string; text: string }> =
  {
    running: { color: "processing", text: "执行中" },
    success: { color: "success", text: "成功" },
    failed: { color: "error", text: "失败" },
    canceled: { color: "default", text: "已取消" },
  };

/** 状态标签 */
export function StatusTag({ status }: { status: TaskStatus }) {
  const meta = STATUS_META[status] ?? { color: "default", text: status };
  return <Tag color={meta.color}>{meta.text}</Tag>;
}

/** 类型展示名（与后端 internal/model/task 的 Type* 常量一一对应） */
export const TYPE_NAMES: Record<string, string> = {
  app: "应用商店",
  service: "服务管理",
  settings: "系统设置",
  upgrade: "面板升级",
  certificate: "证书签发",
  docker: "容器管理",
  lxc: "LXC 容器",
  data: "数据备份",
  backup: "备份中心",
};
