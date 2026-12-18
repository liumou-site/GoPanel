/**
 * 任务日志抽屉：按需拉详情 + 日志文件增量轮询
 *
 * 与列表分开：列表接口不返回日志正文；抽屉打开时取一次详情与日志，
 * 运行中的任务每 1.5 秒「状态读任务行、日志从上次 offset 之后增量读」，
 * 日志长起来也不重复传输 2MB。自动滚动只在用户原本位于底部时生效，
 * 用户向上翻看历史后暂停跟随，可手动恢复。
 */
import { useEffect, useRef, useState } from "react";
import { Button, Drawer, Progress, Space, Tag } from "antd";
import { getTaskDetail, getTaskLogs } from "@/api/task";
import type { TaskItem } from "@/types/task/response";
import TaskDuration from "@/components/TaskDuration";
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

/** 日志展示上限：仅保留最近 200KB，避免超长日志全量塞进 <pre> 造成卡顿。 */
const MAX_LOG_CHARS = 200_000;
const FOLLOW_THRESHOLD = 40;

function trimLog(text: string): string {
  if (text.length <= MAX_LOG_CHARS) return text;
  return (
    `…（仅显示最近 ${Math.round(MAX_LOG_CHARS / 1024)}KB）\n` +
    text.slice(text.length - MAX_LOG_CHARS)
  );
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
  const [follow, setFollow] = useState(true);
  const logRef = useRef<HTMLPreElement | null>(null);
  const followRef = useRef(true);
  const offsetRef = useRef(-1);

  // 用户滚动时更新跟随状态：只有原本就在底部附近才自动跟随，
  // 向上翻历史时保持当前位置，避免每轮刷新被强制拉回末尾。
  const handleScroll = () => {
    const el = logRef.current;
    if (!el) return;
    const nearBottom =
      el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_THRESHOLD;
    followRef.current = nearBottom;
    setFollow(nearBottom);
  };

  useEffect(() => {
    const id = task?.id;
    if (!open || !id) {
      setDetail(task);
      setLogText("");
      offsetRef.current = -1;
      return;
    }
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let inFlight = false;
    let lastStatus = task?.status ?? "";

    setDetail(task);
    setLogText("");
    offsetRef.current = -1;

    const applyLog = (resp: Awaited<ReturnType<typeof getTaskLogs>>) => {
      if (typeof resp.offset === "number") offsetRef.current = resp.offset;
      if (resp.reset || offsetRef.current < 0 || !resp.logs) {
        if (resp.reset || !resp.logs) {
          setLogText((prev) => (resp.reset ? trimLog(resp.logs ?? "") : prev));
        } else {
          setLogText((prev) =>
            prev ? trimLog(prev + resp.logs) : trimLog(resp.logs),
          );
        }
        return;
      }
      if (offsetRef.current >= 0) {
        setLogText((prev) => trimLog(prev + resp.logs));
      }
    };

    const schedule = () => {
      if (cancelled || lastStatus !== "running") return;
      if (typeof document !== "undefined" && document.hidden) return;
      timer = setTimeout(tick, 1500);
    };

    const tick = async () => {
      if (cancelled || inFlight || lastStatus !== "running") return;
      inFlight = true;
      try {
        const [next, logResp] = await Promise.all([
          getTaskDetail(id),
          getTaskLogs(
            id,
            offsetRef.current >= 0 ? offsetRef.current : undefined,
          ),
        ]);
        if (cancelled) return;
        lastStatus = next.status;
        setDetail(next);
        applyLog(logResp);
      } catch {
        // 忽略单次刷新失败，下一轮继续
      } finally {
        inFlight = false;
        schedule();
      }
    };

    const loadInitial = async () => {
      try {
        const [next, logResp] = await Promise.all([
          getTaskDetail(id),
          getTaskLogs(id),
        ]);
        if (cancelled) return;
        lastStatus = next.status;
        setDetail(next);
        offsetRef.current = -1;
        // 首次必须整体替换，不能走增量追加
        if (typeof logResp.offset === "number") {
          offsetRef.current = logResp.offset;
        }
        setLogText(trimLog(logResp.logs ?? ""));
        schedule();
      } catch {
        if (!cancelled) schedule();
      }
    };

    void loadInitial();

    const onVisibility = () => {
      if (cancelled) return;
      if (document.hidden) {
        if (timer) clearTimeout(timer);
      } else if (!inFlight && lastStatus === "running") {
        void tick();
      }
    };
    document.addEventListener("visibilitychange", onVisibility);
    return () => {
      cancelled = true;
      if (timer) clearTimeout(timer);
      document.removeEventListener("visibilitychange", onVisibility);
    };
    // 仅在抽屉打开/任务 ID 变化时重建轮询；详情状态由 lastStatus 跟踪，
    // 不把 detail 放进依赖，避免每次状态刷新都重建定时器。
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, task?.id]);

  // 自动滚动：只有跟随开关为开时才贴底；用户上滚后由 handleScroll 关闭。
  useEffect(() => {
    if (!followRef.current) return;
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [logText, detail?.current_step]);

  const enableFollow = () => {
    followRef.current = true;
    setFollow(true);
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  };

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
            {!follow && (
              <Button size="small" onClick={enableFollow}>
                跟随最新
              </Button>
            )}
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
            <TaskDuration task={detail} className="task-duration" />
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
          <pre ref={logRef} className="task-logs" onScroll={handleScroll}>
            {logText || "暂无日志"}
          </pre>
        </Space>
      )}
    </Drawer>
  );
}
