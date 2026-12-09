/** 镜像同步的批量栏、目标选择弹窗与进度弹窗（从 ImagesTab 拆出以满足行数门禁）。 */
import TaskProgressModal from "./TaskProgressModal";
import ImagesBatchBar from "./ImagesBatchBar";
import SyncImageModal from "./SyncImageModal";
import type { useImageSync } from "./useImageSync";

interface Props {
  sync: ReturnType<typeof useImageSync>;
}

export default function ImagesSyncPanel({ sync }: Props) {
  return (
    <>
      <ImagesBatchBar
        count={sync.selected.length}
        canSync={sync.hasMultiple && sync.sameSource && sync.allTagged}
        reason={
          !sync.hasMultiple
            ? "需要存在多个 Docker 兼容引擎"
            : !sync.sameSource
              ? "批量同步要求所选镜像来自同一引擎"
              : "无标签镜像不支持同步"
        }
        onSync={() => sync.openFor(sync.selected)}
        onClear={() => sync.setSelected([])}
      />
      <SyncImageModal
        open={sync.target !== null}
        images={sync.target?.images ?? []}
        targets={sync.targetsExcept(sync.target?.fromEndpoint)}
        sourceEndpoint={sync.target?.fromEndpoint ?? ""}
        onCancel={sync.close}
        onSubmit={sync.submit}
      />
      <TaskProgressModal
        taskId={sync.task.task?.taskId ?? null}
        title={sync.task.task?.title ?? ""}
        onClose={sync.task.close}
      />
    </>
  );
}
