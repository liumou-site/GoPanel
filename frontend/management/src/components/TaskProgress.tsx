/** 后台任务进度：轮询任务详情（状态）+ 任务日志文件（实时输出）
 *
 * 任务中心的任务（应用安装、证书签发与续期、镜像拉取等）共用本组件：
 * 请求创建任务后立即返回 taskId，进度与日志都由任务持久化，
 * 因此关掉弹窗也能在「任务中心」继续查看，不依赖任何前端超时。
 *
 * 两条轮询分开：
 *   - getTaskDetail 拿状态 / 步骤 / 进度（低频，够用即可）；
 *   - getTaskLogs 只读任务日志文件 <任务ID>_<类型>.task（可更高频）。
 * 拉取超大镜像时日志会长得很快，把日志读取独立出来就不会拖慢状态轮询，
 * 也避免每轮把整条任务行读一遍。
 *
 * 安装类任务允许「强制终止」（task.force_stop）：立即结束正在执行的外部
 * 命令（拉大镜像 / compose up），不必等当前步骤跑完。
 */
import { useEffect, useRef, useState } from "react";
import { Button, Popconfirm, Progress, Space, Typography, theme } from "antd";
import { getTaskDetail, getTaskLogs } from "@/api/task";
import { useStatusColors } from "@/hooks/useStatusColors";
import { useTaskStop } from "@/hooks/useTaskStop";
import TaskDuration from "./TaskDuration";
import { taskStatusView } from "./TaskProgressStatus";
import type { TaskItem } from "@/types/task/response";
import { formatDateTime } from "@/utils/format";
import "./task-progress.css";

const { Text } = Typography;

/** 任务状态轮询间隔（毫秒） */
const POLL_INTERVAL = 2000;
/** 任务日志轮询间隔（毫秒）：日志读的是文件，可以比状态更频繁 */
const LOG_POLL_INTERVAL = 1000;
/** 日志展示上限：仅保留最近 200KB，避免超长日志全量渲染造成卡顿 */
const MAX_LOG_CHARS = 200_000;
const FOLLOW_THRESHOLD = 40;

function trimTaskLog(text: string): string {
  if (text.length <= MAX_LOG_CHARS) return text;
  return (
    `…（仅显示最近 ${Math.round(MAX_LOG_CHARS / 1024)}KB）\n` +
    text.slice(text.length - MAX_LOG_CHARS)
  );
}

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

export default function TaskProgress({
  taskId,
  onSuccess,
  onFail,
  subject = "执行",
  runningHint = "正在后台执行，可关闭本窗口稍后在「任务中心」查看",
}: TaskProgressProps) {
  const [task, setTask] = useState<TaskItem | null>(null);
  const [logs, setLogs] = useState("");
  const logRef = useRef<HTMLPreElement>(null);
  const finishedRef = useRef(false);
  const followRef = useRef(true);
  const offsetRef = useRef(-1);
  const logTaskIdRef = useRef("");
  // 终止后立刻补一次轮询，不等下一个周期
  const [pollKey, setPollKey] = useState(0);
  const { stopping, cancel, forceStop } = useTaskStop(() =>
    setPollKey((k) => k + 1),
  );

  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    // 同一个组件实例可能切换到另一个 taskId：必须重置完成标记，
    // 否则新任务结束时 onSuccess/onFail 会被误判为「已触发」而永远不回调。
    finishedRef.current = false;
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
      // 页面不可见时跳过本轮请求，但保留轮询链（回到前台后自动继续）
      if (document.hidden) {
        timer = setTimeout(poll, POLL_INTERVAL);
        return;
      }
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

  // 任务日志：独立轮询日志文件（运行中才轮询，结束前补一次拿终态输出）。
  // 使用 offset 增量读取，避免每秒把 2MB 尾段重复传一遍。
  useEffect(() => {
    let stopped = false;
    let timer: ReturnType<typeof setTimeout>;
    let inFlight = false;
    const running = task?.status === "running" || task == null;
    // 仅 taskId 变化时清空旧日志与偏移；状态 running→success 时保留 offset，
    // 只增量补最后一帧，不能把整份日志再拉一遍。
    if (logTaskIdRef.current !== taskId) {
      logTaskIdRef.current = taskId;
      setLogs("");
      offsetRef.current = -1;
    }

    const fetchLogs = async () => {
      if (stopped || inFlight) return;
      inFlight = true;
      try {
        const resp = await getTaskLogs(
          taskId,
          offsetRef.current >= 0 ? offsetRef.current : undefined,
        );
        if (!stopped) {
          if (offsetRef.current < 0 || resp.reset) {
            setLogs(trimTaskLog(resp.logs ?? ""));
          } else if (resp.logs) {
            setLogs((prev) => trimTaskLog(prev + resp.logs));
          }
          if (typeof resp.offset === "number") offsetRef.current = resp.offset;
        }
      } catch {
        // 单次读取失败不打断，下个周期重试
      } finally {
        inFlight = false;
      }
      if (!stopped && running) {
        timer = setTimeout(fetchLogs, LOG_POLL_INTERVAL);
      }
    };
    void fetchLogs();
    return () => {
      stopped = true;
      clearTimeout(timer);
    };
  }, [taskId, task?.status]);

  // 日志自动滚动：仅当用户原本就在底部附近时跟随，避免翻看历史被拉回。
  useEffect(() => {
    if (!followRef.current) return;
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight;
    }
  }, [logs, task?.current_step]);

  const handleLogScroll = () => {
    const el = logRef.current;
    if (!el) return;
    followRef.current =
      el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_THRESHOLD;
  };

  const { token } = theme.useToken();
  const { success, error, warning } = useStatusColors();
  const view = taskStatusView(task?.status ?? "running", subject, runningHint, {
    success,
    error,
    warning,
    running: token.colorPrimary,
  });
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
      {task && (
        <Text type="secondary" className="task-progress-time">
          <TaskDuration task={task} className="task-duration" />
        </Text>
      )}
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
      <pre
        ref={logRef}
        className="task-progress-logs"
        onScroll={handleLogScroll}
      >
        {logs || "正在启动后台任务…"}
      </pre>
      {task?.status !== "running" && task?.updated && (
        <Text type="secondary" className="task-progress-time">
          完成时间：{formatDateTime(task.updated * 1000)}
        </Text>
      )}
    </div>
  );
}
