/**
 * 后台任务进度弹窗状态：业务方创建任务后调用 open(taskId, title)，
 * 弹窗关闭时回调 onClosed（用于刷新列表）。
 *
 * Docker 域多处以「创建任务 → 弹进度弹窗」为交互（清理、拉取、创建容器等），
 * 状态与关闭逻辑统一收敛在此，避免每个标签页各写一份重复的 useState。
 */
import { useCallback, useState } from "react";

/** 待展示的进度任务（null 表示弹窗关闭） */
export interface BackgroundTaskRef {
  taskId: string; /** 后台任务 ID */
  title: string; /** 弹窗标题 */
}

export function useBackgroundTask(onClosed?: () => void) {
  const [task, setTask] = useState<BackgroundTaskRef | null>(null);

  /** 打开进度弹窗（任务创建成功后调用） */
  const open = useCallback((taskId: string, title: string) => {
    setTask({ taskId, title });
  }, []);

  /** 关闭进度弹窗并触发列表刷新回调 */
  const close = useCallback(() => {
    setTask(null);
    onClosed?.();
  }, [onClosed]);

  return { task, open, close };
}
