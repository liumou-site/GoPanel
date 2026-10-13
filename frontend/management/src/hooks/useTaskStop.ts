/**
 * 任务终止操作：区分「温和取消」与「强制终止」，把提示文案与错误处理收敛在一处。
 *
 * 后台任务有两种停法，用户看到的差别是「等多久」：
 *   - 取消：当前步骤跑完才停（适合只是想收手的场景）；
 *   - 强制终止：立即结束正在执行的外部命令（拉大镜像、compose up 等），
 *     仅对无害任务开放（任务的 force_stop 为 true，如安装类）。
 *
 * 安装向导、任务中心、Docker 进度弹窗都复用这里，避免各写一份文案。
 */
import { useCallback, useState } from "react";
import { message } from "antd";
import { cancelTask, forceStopTask } from "@/api/task";
import { reportError } from "@/utils/error";

export function useTaskStop(onDone?: () => void) {
  const [stopping, setStopping] = useState(false);

  /** 温和取消：当前步骤结束后停止 */
  const cancel = useCallback(
    async (id: string) => {
      setStopping(true);
      try {
        await cancelTask(id);
        message.success("已发送取消请求，任务将在当前步骤结束后停止");
        onDone?.();
      } catch (err) {
        message.error(reportError(err, "取消失败"));
      } finally {
        setStopping(false);
      }
    },
    [onDone],
  );

  /** 强制终止：立即结束正在执行的命令（仅无害任务可用） */
  const forceStop = useCallback(
    async (id: string) => {
      setStopping(true);
      try {
        await forceStopTask(id);
        message.success("已强制终止，任务将很快结束");
        onDone?.();
      } catch (err) {
        message.error(reportError(err, "强制终止失败"));
      } finally {
        setStopping(false);
      }
    },
    [onDone],
  );

  return { stopping, cancel, forceStop };
}
