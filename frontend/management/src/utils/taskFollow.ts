/**
 * 后台任务等待工具：轮询任务详情直到终态。
 *
 * 适用场景：操作已转为后台任务（接口只返回 task_id），但调用方希望
 * 「发起 → 等待 → 拿到结果」保持在同一段逻辑里（如备份下载：任务成功后
 * 自动触发产物下载）。需要可视化进度的场景请直接用 TaskProgressModal。
 */
import { getTaskDetail } from "@/api/task";
import type { TaskItem } from "@/types/task/response";

interface WaitOptions {
  /** 轮询间隔（毫秒），默认 2 秒 */
  intervalMs?: number;
  /** 最长等待时长（毫秒），默认 30 分钟 */
  timeoutMs?: number;
}

/** 等待任务到终态（success / failed / canceled），返回最终任务详情 */
export async function waitTaskTerminal(
  taskId: string,
  opts: WaitOptions = {},
): Promise<TaskItem> {
  const interval = opts.intervalMs ?? 2000;
  const timeout = opts.timeoutMs ?? 30 * 60 * 1000;
  const deadline = Date.now() + timeout;
  for (;;) {
    const task = await getTaskDetail(taskId);
    if (task.status !== "running") {
      return task;
    }
    if (Date.now() >= deadline) {
      throw new Error("等待任务超时，请稍后在任务中心查看结果");
    }
    await new Promise((resolve) => setTimeout(resolve, interval));
  }
}
