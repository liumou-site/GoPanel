/** 任务耗时展示：执行中每秒刷新已耗时，结束后展示总耗时 */
import { useEffect, useState } from "react";
import type { TaskItem } from "@/types/task/response";
import { formatTaskDuration } from "@/utils/format";

interface Props {
  /** 任务行；只依赖时间戳与状态，列表轮询替换对象也能正常复用 */
  task: Pick<TaskItem, "created" | "updated" | "status">;
  /** 附加样式类 */
  className?: string;
  /** 是否展示「已耗时 / 总耗时」前缀，默认开启 */
  showLabel?: boolean;
}

export default function TaskDuration({
  task,
  className,
  showLabel = true,
}: Props) {
  const running = task.status === "running";
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!running) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, [running, task.created]);

  if (!task.created) return <span className={className}>-</span>;

  const end = running ? Math.floor(now / 1000) : task.updated;
  if (!end) return <span className={className}>-</span>;

  const text = formatTaskDuration(task.created, end);
  return (
    <span className={className}>
      {showLabel ? `${running ? "已耗时" : "总耗时"} ${text}` : text}
    </span>
  );
}
