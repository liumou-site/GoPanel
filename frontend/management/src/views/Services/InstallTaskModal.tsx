/** 服务在线安装进度弹窗：复用共享任务进度组件，实时展示安装命令输出 */

import { Modal } from "antd";
import TaskProgress from "@/components/TaskProgress";
import type { TaskItem } from "@/types/task/response";

interface InstallTaskModalProps {
  /** 安装任务（null 表示弹窗关闭） */
  task: { id: string; name: string } | null;
  /** 任务成功回调（刷新服务列表） */
  onDone: (task: TaskItem) => void;
  /** 关闭弹窗（任务转后台继续执行） */
  onClose: () => void;
}

export default function InstallTaskModal({
  task,
  onDone,
  onClose,
}: InstallTaskModalProps) {
  return (
    <Modal
      title={task ? `在线安装：${task.name}` : "在线安装"}
      open={!!task}
      onCancel={onClose}
      destroyOnHidden
      width={640}
      footer={null}
    >
      {task && (
        <TaskProgress
          taskId={task.id}
          subject="安装"
          runningHint="正在后台安装，安装输出实时展示；可关闭本窗口稍后在「任务中心」查看"
          onSuccess={onDone}
          onFail={() => undefined}
        />
      )}
    </Modal>
  );
}
