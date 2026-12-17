/** 任务耗时展示：执行中默认每 0.5 秒刷新已耗时，结束后展示总耗时 */
import { useEffect, useRef, useState } from "react";
import type { TaskItem } from "@/types/task/response";
import { formatTaskDuration } from "@/utils/format";

interface Props {
  /** 任务行；只依赖时间戳与状态，列表轮询替换对象也能正常复用 */
  task: Pick<TaskItem, "created" | "updated" | "status" | "server_time">;
  /** 附加样式类 */
  className?: string;
  /** 是否展示「已耗时 / 总耗时」前缀，默认开启 */
  showLabel?: boolean;
}

/**
 * 执行中耗时按**服务端时钟**锚定：以本轮轮询拿到的 server_time（缺省退回
 * updated）为基准，两次轮询之间只叠加本地时钟的增量（now - clientAt）。
 * 不能直接用 Date.now() - created —— 浏览器与服务端时钟有偏差时，偏差会被
 * 整段算进「已耗时」（现场曾出现任务刚开始就显示 1 分 11 秒）。
 */
export default function TaskDuration({
  task,
  className,
  showLabel = true,
}: Props) {
  const running = task.status === "running";
  const [now, setNow] = useState(() => Date.now());
  // 服务端时间锚点：serverAt 为最近一次拿到的服务端基准，clientAt 为当时本地时钟
  const anchorRef = useRef<{ serverAt: number; clientAt: number } | null>(null);

  useEffect(() => {
    if (!running) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 500);
    return () => window.clearInterval(timer);
  }, [running, task.created]);

  if (!task.created) return <span className={className}>-</span>;

  let end: number;
  if (running) {
    const serverAt =
      task.server_time && task.server_time > 0
        ? task.server_time
        : task.updated;
    let anchor = anchorRef.current;
    if (!anchor || anchor.serverAt !== serverAt) {
      anchor = { serverAt, clientAt: Date.now() };
      anchorRef.current = anchor;
    }
    const elapsed =
      Math.max(0, anchor.serverAt - task.created) +
      Math.max(0, (now - anchor.clientAt) / 1000);
    end = task.created + elapsed;
  } else {
    anchorRef.current = null;
    end = task.updated;
  }
  if (!end) return <span className={className}>-</span>;

  const text = formatTaskDuration(task.created, end);
  return (
    <span className={className}>
      {showLabel ? `${running ? "已耗时" : "总耗时"} ${text}` : text}
    </span>
  );
}
