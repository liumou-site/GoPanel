/**
 * 任务日志抽屉：按需拉详情 + 日志文件轮询
 *
 * 与列表分开：列表接口不返回日志正文；抽屉打开时取一次详情与日志，
 * 运行中的任务每 3 秒「状态读任务行、日志读日志文件」分开刷新，
 * 日志长起来也不拖慢状态。日志区自动跟随底部，打开即可看到最新输出
 * （镜像逐层拉取进度写在末尾，不自动滚动会停在上方看起来像没有输出）。
 */
import { useEffect, useRef, useState } from "react";
import { Button, Drawer, Progress, Space, Tag } from "antd";
import { getTaskDetail, getTaskLogs } from "@/api/task";
import type { TaskItem } from "@/types/task/response";
import { StatusTag } from "./TaskTags";

interface Props {
  /** 当前查看的任务（列表行或详情） */
  task: TaskItem | null;
  /** 抽屉是否打开 */
  open: boolean;
  /** 关闭回调 */
  onClose: () => void;
  /** 终止操作进行中 */
  stopping: boolean;
  /** 温和取消 */
  onCancel: (id: string) => void;
  /** 强制终止 */
  onForceStop: (id: string) => void;
}

export default function TaskLogDrawer({
  task,
  open,
  onClose,
  stopping,
  onCancel,
  onForceStop,
}: Props) {
  const [detail, setDetail] = useState<TaskItem | null>(task);
  const [logText, setLogText] = useState("");
  const logRef = useRef<HTMLPreElement | null>(null);
  const timerRef = useRef<ReturnType<typeof setInterval> | undefined>(
    undefined,
  );

  // 打开即拉详情与日志（列表行里的 logs 是空的）
  useEffect(() => {
    setDetail(task);
    setLogText("");
    if (!open || !task?.id) return;
    getTaskDetail(task.id)
      .then(setDetail)
      .catch(() => undefined);
    getTaskLogs(task.id)
      .then((resp) => setLogText(resp.logs ?? ""))
      .catch(() => undefined);
  }, [open, task]);

  // 运行中轮询：状态与日志分开请求，任一失败只跳过本次
  const runningId = detail?.status === "running" ? detail.id : "";
  useEffect(() => {
    clearInterval(timerRef.current);
    if (!open || !runningId) return;
    timerRef.current = setInterval(async () => {
      try {
        const [next, logResp] = await Promise.all([
          getTaskDetail(runningId),
          getTaskLogs(runningId),
        ]);
        setDetail(next);
        setLogText(logResp.logs ?? "");
      } catch {
        // 忽略单次刷新失败
      }
    }, 3000);
    return () => clearInterval(timerRef.current);
  }, [open, runningId]);

  // 日志自动滚动到底部：打开抽屉 / 轮询追加 / 步骤切换时都跟随最新输出
  useEffect(() => {
    if (logRef.current) {
      logRef.current.scrollTop = logRef.current.scrollHeight;
    }
  }, [logText, detail?.current_step]);

  // 命令行按行拆开：详情接口给的是「每行一条」的原文
  const commands = (detail?.commands ?? "")
    .split("\n")
    .map((line) => line.trim())
    .filter(Boolean);

  return (
    <Drawer
      title={detail ? `任务日志：${detail.name}` : "任务日志"}
      size={720}
      open={open}
      onClose={onClose}
      destroyOnHidden
      extra={
        detail?.status === "running" ? (
          <Space>
            <Tag color="processing">执行中（日志自动刷新）</Tag>
            <Button
              size="small"
              loading={stopping}
              onClick={() => onCancel(detail.id)}
            >
              取消
            </Button>
            {detail.force_stop && (
              <Button
                size="small"
                danger
                loading={stopping}
                onClick={() => onForceStop(detail.id)}
              >
                强制终止
              </Button>
            )}
          </Space>
        ) : null
      }
    >
      {detail && (
        <Space orientation="vertical" size={8} style={{ width: "100%" }}>
          <Space wrap>
            <StatusTag status={detail.status} />
            {detail.status === "running" && (
              <Progress
                percent={detail.progress}
                size="small"
                style={{ width: 200 }}
              />
            )}
            {detail.current_step && <Tag>{detail.current_step}</Tag>}
          </Space>
          {detail.status === "success" && detail.result && (
            <div className="task-result">{detail.result}</div>
          )}
          {detail.error_msg && (
            <div className="task-error">{detail.error_msg}</div>
          )}
          {commands.length > 0 && (
            <div className="task-commands">
              <div className="task-commands-title">
                执行命令（{commands.length}）
              </div>
              <pre className="task-commands-body">
                {commands.map((cmd) => `$ ${cmd}`).join("\n")}
              </pre>
            </div>
          )}
          <pre ref={logRef} className="task-logs">
            {logText || "暂无日志"}
          </pre>
        </Space>
      )}
    </Drawer>
  );
}
