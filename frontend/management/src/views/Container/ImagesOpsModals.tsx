/** 镜像构建与构建 / 扫描任务进度弹窗 */
import ImageBuildModal from "./ImageBuildModal";
import TaskProgressModal from "./TaskProgressModal";

interface Props {
  buildOpen: boolean;
  engine?: string;
  onCloseBuild: () => void;
  onTaskCreated: (taskId: string, title: string) => void;
  taskId: string | null;
  taskTitle: string;
  onCloseTask: () => void;
}

export default function ImagesOpsModals({
  buildOpen,
  engine,
  onCloseBuild,
  onTaskCreated,
  taskId,
  taskTitle,
  onCloseTask,
}: Props) {
  return (
    <>
      <ImageBuildModal
        open={buildOpen}
        endpoint={engine || undefined}
        onCancel={onCloseBuild}
        onTaskCreated={onTaskCreated}
      />
      <TaskProgressModal
        taskId={taskId}
        title={taskTitle}
        onClose={onCloseTask}
      />
    </>
  );
}
