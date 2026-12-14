/**
 * 后台任务进度弹窗（参考 1Panel 的任务进度弹窗）：
 * Docker 域各类后台任务（编排更新 / 镜像拉取更新等）通用——任务在后台执行，
 * 此弹窗轮询任务详情展示步骤、进度与实时日志。关闭弹窗不影响任务，
 * 可随时在「任务中心」打开同一任务继续查看实时进度。
 */
import { useEffect, useRef, useState } from "react";
import { DownloadOutlined } from "@ant-design/icons";
import {
  Alert,
  Button,
  Modal,
  Popconfirm,
  Progress,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { downloadTaskArtifact, getTaskDetail } from "@/api/task";
import { useTaskStop } from "@/hooks/useTaskStop";
import TaskDuration from "@/components/TaskDuration";
import { reportError } from "@/utils/error";
import type { TaskItem } from "@/types/task/response";
import "./container.css";

interface Props {
  /** 后台任务 ID（null 表示弹窗关闭） */
  taskId: string | null;
  /** 弹窗标题（如「更新编排：demo」「更新镜像：nginx:1.27」） */
  title: string;
  onClose: () => void;
  /** 任务到终态时回调一次（success / failed / canceled），父组件可借此刷新列表 */
  onTerminal?: (task: TaskItem) => void;
}

/** 状态标签文案与颜色 */
const STATUS_META: Record<string, { color: string; text: string }> = {
  running: { color: "processing", text: "执行中" },
  success: { color: "success", text: "成功" },
  failed: { color: "error", text: "失败" },
  canceled: { color: "default", text: "已取消" },
};

export default function TaskProgressModal({
  taskId,
  title,
  onClose,
  onTerminal,
}: Props) {
  const [task, setTask] = useState<TaskItem | null>(null);
  const [reloadKey, setReloadKey] = useState(0);
  const logsRef = useRef<HTMLPreElement | null>(null);
  // 终止后立刻拉一次状态，不用等下一个轮询周期
  const { stopping, cancel, forceStop } = useTaskStop(() =>
    setReloadKey((k) => k + 1),
  );
  // 终态回调只触发一次：用 ref 记录已触发的任务 ID，轮询重试不会重复回调
  const firedRef = useRef<string | null>(null);
  const onTerminalRef = useRef(onTerminal);
  onTerminalRef.current = onTerminal;

  // 轮询任务详情：执行中每 3 秒刷新，终态后停止
  useEffect(() => {
    setTask(null);
    firedRef.current = null;
    if (!taskId) return;
    let cancelled = false;
    const poll = async () => {
      try {
        const detail = await getTaskDetail(taskId);
        if (!cancelled) setTask(detail);
        if (
          !cancelled &&
          detail.status !== "running" &&
          firedRef.current !== detail.id
        ) {
          firedRef.current = detail.id;
          onTerminalRef.current?.(detail);
        }
      } catch {
        // 忽略单次刷新失败
      }
    };
    poll();
    const timer = setInterval(poll, 3000);
    return () => {
      cancelled = true;
      clearInterval(timer);
    };
  }, [taskId, reloadKey]);

  // 执行中日志自动滚动到底部（tail 效果）
  useEffect(() => {
    if (task?.status === "running" && logsRef.current) {
      logsRef.current.scrollTop = logsRef.current.scrollHeight;
    }
  }, [task]);

  const handleDownload = async () => {
    if (!task) return;
    try {
      await downloadTaskArtifact(task.id);
    } catch (err) {
      message.error(reportError(err, "下载失败"));
    }
  };

  const running = task?.status === "running";
  const downloadable = Boolean(
    task?.status === "success" &&
    task.artifact_expires_at &&
    task.artifact_expires_at * 1000 > Date.now(),
  );
  const meta = (task && STATUS_META[task.status]) || null;
  const progressStatus =
    task?.status === "failed"
      ? "exception"
      : task?.status === "success"
        ? "success"
        : "active";

  return (
    <Modal
      title={title}
      open={Boolean(taskId)}
      onCancel={onClose}
      width={760}
      mask={{ closable: !running }}
      footer={null}
      destroyOnHidden
    >
      {task ? (
        <div className="compose-update-progress">
          <div className="compose-update-status">
            {meta && <Tag color={meta.color}>{meta.text}</Tag>}
            {running && (
              <Progress
                percent={task.progress}
                size="small"
                status={progressStatus}
                style={{ width: 240 }}
              />
            )}
            {task.current_step && <Tag>{task.current_step}</Tag>}
            {running && (
              <Space size={4}>
                <Button
                  size="small"
                  loading={stopping}
                  onClick={() => cancel(task.id)}
                >
                  取消
                </Button>
                {task.force_stop && (
                  <Popconfirm
                    title="强制终止该任务？"
                    description="正在执行的外部命令（拉镜像 / 启动容器）会被立即结束，可能留下未完成的中间状态，可重新执行。"
                    okText="强制终止"
                    okButtonProps={{ danger: true }}
                    onConfirm={() => forceStop(task.id)}
                  >
                    <Button size="small" danger loading={stopping}>
                      强制终止
                    </Button>
                  </Popconfirm>
                )}
              </Space>
            )}
          </div>
          <TaskDuration task={task} className="task-duration" />
          {/* 任务结果 / 错误一律按原文展示（pre 保留换行与缩进），
              前端不再二次归纳成「成功」「失败原因」这类结论 —— 原文里
              才带着引擎或上游真正说的话 */}
          {task.status === "success" && task.result && (
            <Alert
              type="success"
              showIcon
              title="任务结果（原文）"
              description={<pre className="task-raw-pre">{task.result}</pre>}
              action={
                downloadable ? (
                  <Button
                    type="primary"
                    size="small"
                    icon={<DownloadOutlined />}
                    onClick={() => void handleDownload()}
                  >
                    下载产物
                  </Button>
                ) : undefined
              }
            />
          )}
          {task.status === "failed" && task.error_msg && (
            <Alert
              type="error"
              showIcon
              title="任务失败原文"
              description={<pre className="task-raw-pre">{task.error_msg}</pre>}
            />
          )}
          <pre ref={logsRef} className="compose-update-logs">
            {task.logs || "暂无日志"}
          </pre>
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            任务在后台执行，关闭弹窗不影响任务；可随时在「任务中心」打开任务查看实时进度与结果。
          </Typography.Text>
        </div>
      ) : (
        <Typography.Text type="secondary">正在获取任务信息…</Typography.Text>
      )}
    </Modal>
  );
}
