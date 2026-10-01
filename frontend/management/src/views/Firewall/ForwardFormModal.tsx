/** 端口转发新增表单弹窗（与后端 PortForwardOption 对应） */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Select, message } from "antd";
import { addPortForward } from "@/api/firewall";
import type { PortForwardForm } from "@/types/firewall/request";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开 */
  backend?: string; /** 转发后端，空=自动探测 */
  onCancel: () => void; /** 取消回调 */
  onSuccess: () => void; /** 成功回调 */
}

const portRule = [
  { required: true, message: "请输入端口" },
  { pattern: /^\d+$/, message: "请输入 1~65535 的端口号" },
];

export default function ForwardFormModal({
  open,
  backend,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<PortForwardForm>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open) {
      form.setFieldsValue({ protocol: "tcp", dst_ip: "127.0.0.1" });
    }
  }, [open, form]);

  const handleOk = async () => {
    let values: PortForwardForm;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      await addPortForward({ ...values, backend });
      message.success("转发规则已添加");
      form.resetFields();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加转发规则失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="新增端口转发"
      open={open}
      onCancel={onCancel}
      onOk={handleOk}
      confirmLoading={submitting}
      destroyOnHidden
      width={560}
    >
      <Form form={form} layout="vertical">
        <Form.Item name="protocol" label="协议" rules={[{ required: true }]}>
          <Select
            options={[
              { value: "tcp", label: "TCP" },
              { value: "udp", label: "UDP" },
            ]}
          />
        </Form.Item>
        <Form.Item
          name="src_port"
          label="源端口（本机入口端口）"
          rules={portRule}
          tooltip="外部访问本机的该端口时将被转发"
        >
          <Input placeholder="如 8080" />
        </Form.Item>
        <Form.Item
          name="dst_ip"
          label="目标 IP"
          tooltip="127.0.0.1 表示转发到本机；其他 IP 表示转发到其他服务器"
        >
          <Input placeholder="127.0.0.1" allowClear />
        </Form.Item>
        <Form.Item name="dst_port" label="目标端口" rules={portRule}>
          <Input placeholder="如 80" />
        </Form.Item>
        <Form.Item
          name="in_iface"
          label="入口网卡"
          tooltip="留空表示所有网卡，如 eth0"
        >
          <Input placeholder="留空表示所有网卡" allowClear />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input placeholder="可选，便于日后识别" allowClear />
        </Form.Item>
      </Form>
    </Modal>
  );
}
