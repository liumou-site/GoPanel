/**
 * 安全码校验弹窗
 *
 * 开启安全码防护后，执行连接类操作（如连通性检测）前需要先输入安全码；
 * 校验通过后本次会话在有效期内（默认 30 分钟）不再重复弹出。
 */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Typography, message } from "antd";
import { verifyBastionSecurity } from "@/api/bastion";
import { reportError } from "@/utils/error";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSuccess: () => void; /** 校验成功回调（必填） */
}

export default function SecurityVerifyModal({
  open,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<{ code: string }>();
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (open) {
      form.resetFields();
    }
  }, [open, form]);

  const handleOk = async () => {
    let values: { code: string };
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setLoading(true);
    try {
      await verifyBastionSecurity(values.code);
      message.success("安全码校验通过");
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "安全码校验失败"));
    } finally {
      setLoading(false);
    }
  };

  return (
    <Modal
      title="安全码校验"
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      confirmLoading={loading}
      destroyOnHidden
    >
      <Typography.Paragraph type="secondary" style={{ marginBottom: 12 }}>
        已开启安全码防护，执行连接/检测操作前需先校验安全码。
        校验通过后本次会话在有效期内无需重复输入。
      </Typography.Paragraph>
      <Form form={form} layout="vertical">
        <Form.Item
          label="安全码"
          name="code"
          rules={[{ required: true, message: "请输入安全码" }]}
        >
          <Input.Password
            autoFocus
            placeholder="请输入安全码"
            onPressEnter={handleOk}
          />
        </Form.Item>
      </Form>
    </Modal>
  );
}
