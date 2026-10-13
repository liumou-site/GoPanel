/** 后台任务进度：轮询任务详情，展示状态 / 步骤 / 进度条 / 实时日志
 *
 * 任务中心的任务（应用安装、证书签发与续期等）共用本组件：
 * 请求创建任务后立即返回 taskId，进度与日志都由任务行持久化，
 * 因此关掉弹窗也能在「任务中心」继续查看，不依赖任何前端超时。
 *
 * 安装类任务允许「强制终止」（task.force_stop）：立即结束正在执行的外部
 * 命令（拉大镜像 / compose up），不必等当前步骤跑完。
 */
import { useEffect, useRef, useState } from "react";
import { Button, Popconfirm, Progress, Space, Typography } from "antd";
import {
  CheckCircleFilled,
  CloseCircleFilled,
  MinusCircleFilled,
  SyncOutlined,
} from "@ant-design/icons";
import { getTaskDetail } from "@/api/task";
import { useTaskStop } from "@/hooks/useTaskStop";
import type { TaskItem } from "@/types/task/response";
import { formatDateTime } from "@/utils/format";
import "./task-progress.css";

const { Text } = Typography;

/** 轮询间隔（毫秒） */
const POLL_INTERVAL = 2000;

interface TaskProgressProps {
  /** 后台任务 ID（创建任务的接口返回） */
  taskId: string;
  /** 任务成功回调（一次） */
  onSuccess: (task: TaskItem) => void;
  /** 任务失败 / 取消回调（一次） */
  onFail: (task: TaskItem) => void;
  /** 业务名称，用于文案（如「安装」「签发证书」），默认「执行」 */
  subject?: string;
  /** 运行中的补充提示（默认引导去任务中心查看） */
  runningHint?: string;
}

/** 状态图标与文案 */
function statusView(status: string, subject: string, runningHint: string) {
  switch (status) {
    case "success":
      return {
        icon: <CheckCircleFilled style={{ color: "#52c41a" }} />,
        text: `${subject}成功`,
      };
    case "failed":
      return {
        icon: <CloseCircleFilled style={{ color: "#ff4d4f" }} />,
        text: `${subject}失败`,
      };
    case "canceled":
      return {
        icon: <MinusCircleFilled style={{ color: "#faad14" }} />,
        text: "任务已取消",
      };
    default:
      return {
        icon: <SyncOutlined spin style={{ color: "#1677ff" }} />,
        text: runningHint,
      };
  }
}

export default function TaskProgress({
  taskId,
  onSuccess,
  onFail,
  subject = "执行",
  runningHint = "正在后台执行，可关闭本窗口稍后在「任务中心」查看",
}: TaskProgressProps) {
  const [task, setTask] = useState<TaskItem | null>(null);
  const logRef = useRef<HTMLPreElement>(null);
  const finishedRef = useRef(false);
  // 终止后立刻补一次轮询，不等下一个周期
  const [pollKey, setPollKey] = useState(0);
  const { stopping, cancel, forceStop } = useTaskStop(() =>
    setPollKey((k) => k + 1),
  );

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
  }, [taskId, pollKey]);

  // 日志自动滚到底部
  useEffect(() => {
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight;
    }
  }, [task?.logs, task?.current_step]);

  const view = statusView(task?.status ?? "running", subject, runningHint);
  const percent = task?.progress ?? 0;

  return (
    <div className="task-progress">
      <div className="task-progress-status">
        {view.icon}
        <span>{view.text}</span>
        {task && (
          <Text type="secondary" className="task-progress-name">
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
        <div className="task-progress-step">当前步骤：{task.current_step}</div>
      )}
      {task?.status === "running" && (
        <Space size={4}>
          <Button
            size="small"
            loading={stopping}
            onClick={() => cancel(taskId)}
          >
            取消
          </Button>
          {task.force_stop && (
            <Popconfirm
              title="强制终止该任务？"
              description="正在执行的外部命令（拉镜像 / 启动容器）会被立即结束，可能留下未完成的中间状态，可重新执行。"
              okText="强制终止"
              okButtonProps={{ danger: true }}
              onConfirm={() => forceStop(taskId)}
            >
              <Button size="small" danger loading={stopping}>
                强制终止
              </Button>
            </Popconfirm>
          )}
        </Space>
      )}
      {task?.result && (
        <div className="task-progress-result">{task.result}</div>
      )}
      {task?.error_msg && (
        <div className="task-progress-error">{task.error_msg}</div>
      )}
      <pre ref={logRef} className="task-progress-logs">
        {task?.logs || "正在启动后台任务…"}
      </pre>
      {task?.status !== "running" && task?.updated && (
        <Text type="secondary" className="task-progress-time">
          完成时间：{formatDateTime(task.updated * 1000)}
        </Text>
      )}
    </div>
  );
}
