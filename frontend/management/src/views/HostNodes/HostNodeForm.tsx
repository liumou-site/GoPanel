/** 主机节点新增/编辑表单 Modal */
import { useEffect } from "react";
import { Form, Input, Modal } from "antd";
import type { HostNodeFormData } from "@/types/host/request";
import "./hostnodes.css";

interface HostNodeFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
  record?: HostNodeFormData | null; /** 编辑时的节点记录（可选，新增时为 null） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (data: HostNodeFormData) => Promise<void>; /** 提交回调（必填） */
}

export default function HostNodeForm({
  open,
  isEdit,
  record,
  onCancel,
  onSubmit,
}: HostNodeFormProps) {
  const [form] = Form.useForm<HostNodeFormData>();

  useEffect(() => {
    if (open) {
      form.setFieldsValue(
        record || { name: "", address: "", token: "", remark: "" },
      );
    }
  }, [open, record, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    await onSubmit(values);
  };

  return (
    <Modal
      title={isEdit ? "编辑节点" : "新增节点"}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      destroyOnClose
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
        <Form.Item
          label="节点令牌"
          name="token"
          tooltip="与节点环境变量 NGING_AGENT_TOKEN 一致；凭据不回传明文，编辑时留空表示不修改"
          rules={[{ required: !isEdit, message: "请输入节点令牌" }]}
        >
          <Input.Password
            placeholder={
              isEdit ? "留空表示不修改已保存的令牌" : "节点 agent 令牌"
            }
          />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
