/** NTP 连通性测试进度弹窗：测试在后台任务执行，复用共享任务进度组件 */
import { Modal } from "antd";
import TaskProgress from "@/components/TaskProgress";
import type { TaskItem } from "@/types/task/response";

interface TimeSyncTestModalProps {
  /** 测试任务（null 表示弹窗关闭） */
  task: { id: string; server: string } | null;
  /** 任务结束（成功 / 失败 / 取消）回调 */
  onDone: (task: TaskItem) => void;
  /** 关闭弹窗（任务转后台继续执行） */
  onClose: () => void;
}

export default function TimeSyncTestModal({
  task,
  onDone,
  onClose,
}: TimeSyncTestModalProps) {
  return (
    <Modal
      title={task ? `测试 NTP 服务：${task.server}` : "测试 NTP 服务"}
      open={!!task}
      onCancel={onClose}
      destroyOnHidden
      width={620}
      footer={null}
    >
      {task && (
        <TaskProgress
          taskId={task.id}
          subject="测试"
          runningHint="正在后台测试 NTP 服务器连通性，结果会实时展示；可关闭本窗口稍后在「任务中心」查看"
          onSuccess={onDone}
          onFail={onDone}
        />
      )}
    </Modal>
  );
}
