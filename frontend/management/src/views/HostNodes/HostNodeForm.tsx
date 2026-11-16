/**
 * 主机节点编辑表单 Modal。
 *
 * 节点只能由节点自助注册产生（主节点不提供新增入口），这里仅编辑
 * 已注册节点的名称 / 地址 / 备注。
 */
import { useEffect } from "react";
import { Form, Input, Modal } from "antd";
import type { HostNodeFormData } from "@/types/host/request";
import "./hostnodes.css";

interface HostNodeFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  record: HostNodeFormData; /** 被编辑的节点记录（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (data: HostNodeFormData) => Promise<void>; /** 提交回调（必填） */
}

export default function HostNodeForm({
  open,
  record,
  onCancel,
  onSubmit,
}: HostNodeFormProps) {
  const [form] = Form.useForm<HostNodeFormData>();

  useEffect(() => {
    if (open) {
      form.setFieldsValue(record);
    }
  }, [open, record, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    await onSubmit(values);
  };

  return (
    <Modal
      title="编辑节点"
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnHidden
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item
          label="节点名称"
          name="name"
          rules={[{ required: true, message: "请输入节点名称" }]}
        >
          <Input placeholder="如：node-beijing" />
        </Form.Item>
        <Form.Item
          label="节点地址"
          name="address"
          rules={[{ required: true, message: "请输入节点地址" }]}
          tooltip="节点上运行的 GoPanel 地址，如 http://10.0.0.2:12395"
        >
          <Input placeholder="http://10.0.0.2:12395" />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
