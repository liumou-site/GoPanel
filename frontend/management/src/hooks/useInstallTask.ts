/**
 * 安装后台任务状态逻辑：apply 返回 task_id 后进入进度步轮询，
 * 任务成功 / 失败回调收敛在此（与安装向导步骤编排解耦）。
 */
import { useCallback, useState } from "react";
import { message } from "antd";
import type { TaskItem } from "@/types/task/response";

export function useInstallTask(onInstalled: () => void) {
  /** 后台安装任务 ID（apply 返回后进入进度步轮询） */
  const [taskId, setTaskId] = useState("");

  /** 后台安装任务成功 */
  const handleTaskSuccess = useCallback(
    (_task: TaskItem) => {
      message.success("安装成功，容器已启动");
      onInstalled();
    },
    [onInstalled],
  );

  /** 后台安装任务失败 / 取消 */
  const handleTaskFail = useCallback((task: TaskItem) => {
    message.error(task.error_msg || "安装失败，详见任务日志");
  }, []);

  return { taskId, setTaskId, handleTaskSuccess, handleTaskFail };
}
