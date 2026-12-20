/**
 * 安装后台任务状态逻辑：apply 返回 task_id 后进入进度步轮询，
 * 任务成功 / 失败回调收敛在此（与安装向导步骤编排解耦）。
 */
import { useCallback, useState } from "react";
import { message } from "antd";
import type { TaskItem } from "@/types/task/response";
import { taskFailureMessage } from "@/utils/error";

type InstallTaskPromptOptions = {
  /** 本次安装选择的部署类型（多类型应用由向导选择；空表示沿用应用主类型） */
  installType?: string;
  /** 应用主类型（docker / binary），installType 为空时兜底 */
  appType?: string;
  /** 是否勾选安装后自动启动 */
  autoStart: boolean;
};

/** 按部署类型生成成功提示：二进制应用不能提示「容器已启动」。 */
function installSuccessText(opts: InstallTaskPromptOptions): string {
  const binary = (opts.installType || opts.appType) === "binary";
  if (binary) {
    return opts.autoStart
      ? "安装成功，二进制服务已启动（systemd 管理）"
      : "安装成功，二进制服务已落盘（未自动启动）";
  }
  return opts.autoStart
    ? "安装成功，容器已启动"
    : "安装成功，编排文件已落盘（未自动启动）";
}

export function useInstallTask(
  onInstalled: () => void,
  opts: InstallTaskPromptOptions,
) {
  /** 后台安装任务 ID（apply 返回后进入进度步轮询） */
  const [taskId, setTaskId] = useState("");

  /** 后台安装任务成功 */
  const handleTaskSuccess = useCallback(
    (_task: TaskItem) => {
      message.success(installSuccessText(opts));
      onInstalled();
    },
    [onInstalled, opts.installType, opts.appType, opts.autoStart],
  );

  /** 后台安装任务失败 / 取消 */
  const handleTaskFail = useCallback((task: TaskItem) => {
    message.error(taskFailureMessage(task));
  }, []);

  return { taskId, setTaskId, handleTaskSuccess, handleTaskFail };
}
