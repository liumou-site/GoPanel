/** 容器页多个后台任务共用的进度弹窗渲染。 */
import TaskProgressModal from "./TaskProgressModal";
import type { BackgroundTaskRef } from "@/hooks/useBackgroundTask";

export default function ContainerProgress({
  task,
  onClose,
}: {
  task: BackgroundTaskRef | null;
  onClose: () => void;
}) {
  return (
    <TaskProgressModal
      taskId={task?.taskId ?? null}
      title={task?.title ?? ""}
      onClose={onClose}
    />
  );
}
