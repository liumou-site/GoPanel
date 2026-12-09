/** 镜像页弹窗集合：从 ImagesTab 拆出，避免单文件行数超过门禁。 */
import CleanImagesModal from "./CleanImagesModal";
import ImageDetailDrawer from "./ImageDetailDrawer";
import PullImageModal from "./PullImageModal";
import TaskProgressModal from "./TaskProgressModal";
import UploadImageModal from "./UploadImageModal";
import type { BackgroundTaskRef } from "@/hooks/useBackgroundTask";
import type { DockerImageDetail } from "@/types/container/detail";

interface Props {
  detail: DockerImageDetail | null;
  detailOpen: boolean;
  detailLoading: boolean;
  onCloseDetail: () => void;
  pullOpen: boolean;
  onClosePull: () => void;
  importOpen: boolean;
  onCloseImport: () => void;
  onImported: () => void;
  cleanOpen: boolean;
  onCloseClean: () => void;
  onTaskCreated: (taskId: string, title: string) => void;
  updateTask: BackgroundTaskRef | null;
  onCloseUpdateTask: () => void;
  exportTask: { id: string; title: string } | null;
  onCloseExportTask: () => void;
}

/** 镜像页全部弹窗与进度视图；状态由父组件持有，这里只负责渲染。 */
export default function ImagesTabModals({
  detail,
  detailOpen,
  detailLoading,
  onCloseDetail,
  pullOpen,
  onClosePull,
  importOpen,
  onCloseImport,
  onImported,
  cleanOpen,
  onCloseClean,
  onTaskCreated,
  updateTask,
  onCloseUpdateTask,
  exportTask,
  onCloseExportTask,
}: Props) {
  return (
    <>
      <ImageDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={onCloseDetail}
      />
      <PullImageModal
        open={pullOpen}
        onCancel={onClosePull}
        onTaskCreated={onTaskCreated}
      />
      <UploadImageModal
        open={importOpen}
        onCancel={onCloseImport}
        onDone={onImported}
      />
      <CleanImagesModal
        open={cleanOpen}
        onCancel={onCloseClean}
        onTaskCreated={onTaskCreated}
      />
      <TaskProgressModal
        taskId={updateTask?.taskId ?? null}
        title={updateTask?.title ?? ""}
        onClose={onCloseUpdateTask}
      />
      <TaskProgressModal
        taskId={exportTask?.id ?? null}
        title={exportTask?.title ?? ""}
        onClose={onCloseExportTask}
      />
    </>
  );
}
