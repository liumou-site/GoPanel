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
import {
  ContainerCommitModal,
  ContainerRenameModal,
} from "./ContainerMoreModals";
import type { ContainerTabState } from "./useContainerTabState";

export default function ContainersTabModals({
  state,
}: {
  state: ContainerTabState;
}) {
  const s = state;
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
      <ContainerCommitModal
        target={s.commitTarget}
        onClose={() => s.setCommitTarget(null)}
        onDone={() => s.load()}
      />
    </>
  );
}
