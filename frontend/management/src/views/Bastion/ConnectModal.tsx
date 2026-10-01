/**
 * 连接时凭据输入弹窗
 *
 * 主机配置为「不记住凭据」（或缺少托管凭据）时，发起连接前弹出：
 * 临时输入密码或私钥，凭据仅用于本次连接的一次性票据，不落库。
 */
import { useEffect, useState } from "react";
import { Alert, Button, Form, Input, Modal } from "antd";
import type { BastionHost } from "@/types/bastion/response";
import type { BastionConnectPayload } from "@/types/bastion/request";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  host?: BastionHost | null; /** 目标主机信息（可选，编辑时传入） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    payload: BastionConnectPayload,
  ) => Promise<void>; /** 提交连接凭据回调（必填） */
}

export default function ConnectModal({
  open,
  host,
  onCancel,
  onSubmit,
}: Props) {
  const [form] = Form.useForm<BastionConnectPayload>();
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    if (open && host) {
      form.setFieldsValue({
        username: host.username,
        password: "",
        private_key: "",
        passphrase: "",
      });
    }
  }, [open, host, form]);

  const handleOk = async () => {
    const values = await form.validateFields();
    setSubmitting(true);
    try {
      await onSubmit(values);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title={`连接 ${host?.name ?? ""}`}
      open={open}
      onOk={handleOk}
      onCancel={onCancel}
      width={560}
      destroyOnClose
      footer={[
        <Button key="cancel" onClick={onCancel}>
          取消
        </Button>,
        <Button key="ok" type="primary" loading={submitting} onClick={handleOk}>
          连接
        </Button>,
      ]}
    >
      <Alert
        type="info"
        showIcon
        message="该主机未保存凭据，请临时输入。凭据仅用于本次连接，不会被保存。"
        style={{ marginBottom: 12 }}
      />
      <Form form={form} layout="vertical">
        <Form.Item
          label="登录用户"
          name="username"
          rules={[{ required: true, message: "请输入登录用户" }]}
        >
          <Input placeholder="如：root" autoComplete="off" />
        </Form.Item>
        {host?.auth_type === "key" ? (
          <>
            <Form.Item
              label="私钥内容"
              name="private_key"
              rules={[{ required: true, message: "请粘贴私钥" }]}
              tooltip="支持 OpenSSH / PEM 格式"
            >
              <Input.TextArea
                rows={7}
                placeholder="-----BEGIN OPENSSH PRIVATE KEY----- ..."
              />
            </Form.Item>
            <Form.Item label="私钥口令" name="passphrase">
              <Input.Password placeholder="可选，私钥加密口令" />
            </Form.Item>
          </>
        ) : (
          <Form.Item
            label="登录密码"
            name="password"
            rules={[{ required: true, message: "请输入登录密码" }]}
          >
            <Input.Password placeholder="登录密码" autoComplete="off" />
          </Form.Item>
        )}
      </Form>
    </Modal>
  );
}
