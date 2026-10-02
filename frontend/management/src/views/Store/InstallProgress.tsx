/** 安装进度步：任务创建后轮询任务详情，实时展示步骤 / 进度条 / 日志输出 */
import { useEffect, useRef, useState } from "react";
import { Progress, Typography } from "antd";
import {
  CheckCircleFilled,
  CloseCircleFilled,
  MinusCircleFilled,
  SyncOutlined,
} from "@ant-design/icons";
import { getTaskDetail } from "@/api/task";
import type { TaskItem } from "@/types/task/response";
import { formatDateTime } from "@/utils/format";
import "./install-progress.css";

const { Text } = Typography;

const POLL_INTERVAL = 2000;

interface InstallProgressProps {
  /** 后台任务 ID（apply 接口返回） */
  taskId: string;
  /** 任务成功回调（一次） */
  onSuccess: (task: TaskItem) => void;
  /** 任务失败 / 取消回调（一次） */
  onFail: (task: TaskItem) => void;
}

/** 状态图标与文案 */
function statusView(status: string) {
  switch (status) {
    case "success":
      return {
        icon: <CheckCircleFilled style={{ color: "#52c41a" }} />,
        text: "安装成功",
      };
    case "failed":
      return {
        icon: <CloseCircleFilled style={{ color: "#ff4d4f" }} />,
        text: "安装失败",
      };
    case "canceled":
      return {
        icon: <MinusCircleFilled style={{ color: "#faad14" }} />,
        text: "任务已取消",
      };
    default:
      return {
        icon: <SyncOutlined spin style={{ color: "#1677ff" }} />,
        text: "正在后台执行，可关闭抽屉稍后在「任务中心」查看",
      };
  }
}

export default function InstallProgress({
  taskId,
  onSuccess,
  onFail,
}: InstallProgressProps) {
  const [task, setTask] = useState<TaskItem | null>(null);
  const logRef = useRef<HTMLPreElement>(null);
  const finishedRef = useRef(false);

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    const fire = (t: TaskItem, kind: "success" | "fail") => {
      if (finishedRef.current) {
        return;
      }
      finishedRef.current = true;
      if (kind === "success") {
        onSuccess(t);
      } else {
        onFail(t);
      }
    };
    const poll = async () => {
      try {
        const detail = await getTaskDetail(taskId);
        if (stopped) {
          return;
        }
        setTask(detail);
        if (detail.status === "running") {
          timer = setTimeout(poll, POLL_INTERVAL);
          return;
        }
        if (detail.status === "success") {
          fire(detail, "success");
        } else {
          fire(detail, "fail");
        }
      } catch {
        // 单次轮询失败不打断：下一个周期重试
        if (!stopped && !finishedRef.current) {
          timer = setTimeout(poll, POLL_INTERVAL * 2);
        }
      }
    };
    poll();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [taskId]);

  // 日志自动滚到底部
  useEffect(() => {
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight;
    }
  }, [task?.logs, task?.current_step]);

  const view = statusView(task?.status ?? "running");
  const percent = task?.progress ?? 0;

  return (
    <div className="install-progress">
      <div className="install-progress-status">
        {view.icon}
        <span>{view.text}</span>
        {task && (
          <Text type="secondary" className="install-progress-name">
            {task.name}
          </Text>
        )}
      </div>
      <Progress
        percent={percent}
        status={
          task?.status === "failed"
            ? "exception"
            : task?.status === "success"
              ? "success"
              : "active"
        }
      />
      {task?.current_step && (
        <div className="install-progress-step">
          当前步骤：{task.current_step}
        </div>
      )}
      {task?.error_msg && (
        <div className="install-progress-error">{task.error_msg}</div>
      )}
      <pre ref={logRef} className="install-progress-logs">
        {task?.logs || "正在启动安装任务…"}
      </pre>
      {task?.status !== "running" && task?.updated && (
        <Text type="secondary" className="install-progress-time">
          完成时间：{formatDateTime(task.updated * 1000)}
        </Text>
      )}
    </div>
  );
}
