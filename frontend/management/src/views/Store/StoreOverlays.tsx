/** 应用商店页公共浮层：应用安装抽屉与仓库同步进度弹窗。 */
import { Modal, message } from "antd";
import TaskProgress from "@/components/TaskProgress";
import type { StoreAppItem } from "@/types/store/response";
import { taskFailureMessage } from "@/utils/error";
import InstallDrawer from "./InstallDrawer";

interface StoreOverlaysProps {
  drawerApp: StoreAppItem | null; /** 正在打开安装抽屉的应用 */
  onCloseDrawer: () => void; // 关闭安装抽屉
  onInstalled: () => void; // 安装完成后的刷新回调
  syncTaskId: string; /** 当前仓库同步任务 ID（空表示无同步弹窗） */
  onCancelSync: () => void; // 关闭同步进度弹窗
  onSyncDone: () => void; // 同步完成后的刷新回调
}

export default function StoreOverlays({
  drawerApp,
  onCloseDrawer,
  onInstalled,
  syncTaskId,
  onCancelSync,
  onSyncDone,
}: StoreOverlaysProps) {
  return (
    <>
      <InstallDrawer
        app={drawerApp}
        open={!!drawerApp}
        onClose={onCloseDrawer}
        onInstalled={onInstalled}
      />
      <Modal
        open={!!syncTaskId}
        title="同步应用仓库"
        footer={null}
        width={640}
        onCancel={onCancelSync}
        destroyOnHidden
      >
        <TaskProgress
          key={syncTaskId}
          taskId={syncTaskId}
          subject="同步仓库"
          runningHint="正在后台拉取仓库源与应用清单，可关闭本窗口稍后在「任务中心」查看"
          onSuccess={(task) => {
            onSyncDone();
            message.success(task.result || "仓库同步完成");
          }}
          onFail={(task) => message.error(taskFailureMessage(task))}
        />
      </Modal>
    </>
  );
}
