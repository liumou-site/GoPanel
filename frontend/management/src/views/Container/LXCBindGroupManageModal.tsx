/** 绑定组管理弹窗。 */
import { Modal } from "antd";
import { LXCBindGroupManager } from "./LXCBindGroupManager";

export function LXCBindGroupManageModal({
  open,
  onClose,
  onChanged,
}: {
  open: boolean;
  onClose: () => void;
  onChanged?: () => void;
}) {
  return (
    <Modal
      title="管理目录绑定组"
      open={open}
      width={860}
      footer={null}
      onCancel={onClose}
      destroyOnHidden
    >
      <LXCBindGroupManager formMode="inline" onChanged={onChanged} />
    </Modal>
  );
}
