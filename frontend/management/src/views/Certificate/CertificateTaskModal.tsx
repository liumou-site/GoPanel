/** 证书后台任务进度弹窗：签发 / 续期任务创建后展示步骤、进度与实时日志
 *
 * 云平台证书走 DNS-01，要等 DNS 生效（可达数分钟）：请求只负责创建任务，
 * 进度由任务中心持久化，因此关掉弹窗也能在「任务中心」继续查看。
 */
import { Button, Modal } from "antd";
import TaskProgress from "@/components/TaskProgress";
import type { TaskItem } from "@/types/task/response";

interface CertificateTaskModalProps {
  /** 后台任务 ID（为空时不渲染内容） */
  taskId: string | null;
  /** 弹窗标题（如「签发证书」） */
  title: string;
  /** 结果文案主体（如「签发」「续期」） */
  subject: string;
  /** 任务成功回调（刷新列表与概览；参数含成功摘要） */
  onSuccess: (task: TaskItem) => void;
  /** 任务失败 / 取消回调 */
  onFail: (task: TaskItem) => void;
  /** 关闭弹窗 */
  onClose: () => void;
}

export default function CertificateTaskModal({
  taskId,
  title,
  subject,
  onSuccess,
  onFail,
  onClose,
}: CertificateTaskModalProps) {
  return (
    <Modal
      title={title}
      open={!!taskId}
      onCancel={onClose}
      destroyOnHidden
      width={640}
      footer={<Button onClick={onClose}>关闭</Button>}
    >
      {taskId && (
        <TaskProgress
          taskId={taskId}
          subject={subject}
          runningHint={`正在后台${subject}，可关闭本窗口稍后在「任务中心」查看进度`}
          onSuccess={onSuccess}
          onFail={onFail}
        />
      )}
    </Modal>
  );
}
