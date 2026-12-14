/**
 * 容器标签页的弹窗/抽屉层：日志、详情、导出预览、创建、任务进度、重命名、提交为镜像。
 * 状态来自 useContainerTabState（从 ContainersTab 拆出以符合单文件行数门禁）。
 */
import { Modal } from "antd";
import ContainerLogViewer from "./ContainerLogViewer";
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import ContainerExportModal from "./ContainerExportModal";
import ContainerCreateModal from "./ContainerCreateModal";
import ContainerProgress from "./ContainerProgress";
import { LXCDiskResizeModal } from "./LXCDiskResizeModal";
import { LXCDiskManageModal } from "./LXCDiskManageModal";
import { LXCResourceModal } from "./LXCResourceModal";
import { LXCStartupModal } from "./LXCStartupModal";
import { LXCBindModal } from "./LXCBindModal";
import {
  LXCCloneModal,
  LXCExportModal,
  LXCTemplateModal,
} from "./LXCArchiveModals";
import {
  ContainerCommitModal,
  ContainerRenameModal,
  ContainerStopModal,
} from "./ContainerMoreModals";
import ContainerRuntimeUpdateModal from "./ContainerRuntimeUpdateModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import type { ContainerTabState } from "./useContainerTabState";

export default function ContainersTabModals({
  state,
}: {
  state: ContainerTabState;
}) {
  const s = state;
  // 模板制作在后台执行：创建任务后打开进度弹窗，关闭后刷新容器/镜像列表。
  const templateTask = useBackgroundTask(s.load);
  return (
    <>
      <Modal
        title={`容器日志 - ${s.logName}`}
        open={s.logOpen}
        onCancel={() => s.setLogOpen(false)}
        footer={null}
        width={920}
        rootClassName="log-viewer-modal"
      >
        <ContainerLogViewer
          type="container"
          target={s.logId}
          title={s.logName}
        />
      </Modal>
      {/* 容器详情抽屉（ISSUE #11：列表点击名称展开） */}
      <ContainerDetailDrawer
        open={s.detailOpen}
        detail={s.detail}
        loading={s.detailLoading}
        engine={s.rows.find((r) => r.id === s.detail?.id)?.engine}
        stat={s.detail ? s.stats[s.detail.id] : undefined}
        onClose={() => s.setDetailOpen(false)}
      />
      {/* 导出预览弹窗：内容只读预览 + 一键复制 + 下载（ISSUE #214） */}
      <ContainerExportModal
        name={s.exportTarget?.name ?? ""}
        detail={s.exportDetail}
        content={s.exportContent}
        loading={s.exportLoading}
        error={s.exportError}
        onReload={() => s.exportTarget && s.reloadExport(s.exportTarget)}
        onClose={s.closeExport}
      />
      <ContainerCreateModal
        open={s.createOpen}
        onCancel={() => s.setCreateOpen(false)}
        onCreated={(name, taskId) => {
          s.setCreateOpen(false);
          s.createTask.open(taskId, `创建容器：${name}`);
        }}
      />
      <ContainerProgress
        task={s.createTask.task}
        onClose={s.createTask.close}
      />
      <ContainerProgress task={s.cleanTask.task} onClose={s.cleanTask.close} />
      <ContainerProgress
        task={s.removeTask.task}
        onClose={s.removeTask.close}
      />
      <ContainerRenameModal
        target={s.renameTarget}
        onClose={() => s.setRenameTarget(null)}
        onDone={() => s.load()}
      />
      <ContainerStopModal
        target={s.stopTarget}
        onClose={() => s.setStopTarget(null)}
        onDone={() => s.load()}
      />
      <ContainerRuntimeUpdateModal
        target={s.runtimeTarget}
        onClose={() => s.setRuntimeTarget(null)}
        onDone={() => s.load()}
      />
      <LXCDiskResizeModal
        target={s.diskTarget}
        onClose={() => s.setDiskTarget(null)}
        onDone={() => s.load()}
      />
      <LXCDiskManageModal
        target={s.dataDiskTarget}
        onClose={() => s.setDataDiskTarget(null)}
        onDone={() => s.load()}
      />
      <LXCResourceModal
        target={s.resourceTarget}
        onClose={() => s.setResourceTarget(null)}
        onDone={() => s.load()}
      />
      <LXCStartupModal
        target={s.startupTarget}
        onClose={() => s.setStartupTarget(null)}
        onDone={() => s.load()}
      />
      <LXCBindModal
        target={s.bindTarget}
        onClose={() => s.setBindTarget(null)}
        onDone={() => s.load()}
      />
      <LXCTemplateModal
        target={s.templateTarget}
        onClose={() => s.setTemplateTarget(null)}
        onTaskCreated={templateTask.open}
      />
      <ContainerProgress
        task={templateTask.task}
        onClose={templateTask.close}
      />
      <LXCCloneModal
        target={s.cloneTarget}
        onClose={() => s.setCloneTarget(null)}
        onDone={() => s.load()}
      />
      <LXCExportModal
        target={s.archiveExportTarget}
        onClose={() => s.setArchiveExportTarget(null)}
      />
      <ContainerCommitModal
        target={s.commitTarget}
        onClose={() => s.setCommitTarget(null)}
        onDone={() => s.load()}
      />
    </>
  );
}
