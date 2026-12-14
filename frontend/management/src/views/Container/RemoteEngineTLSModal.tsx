/** 远程引擎 TLS / mTLS 编辑弹窗：只改连接配置，不改名称与端点 */
import { Alert, Form, Input, Modal, Switch, Typography, message } from "antd";
import { useEffect, useState } from "react";
import { addRemoteContainerEngine } from "@/api/container_engine";
import type { RemoteEngineEntry } from "@/types/manager/settings/container_engine";
import { reportError } from "@/utils/error";

interface Props {
  entry: RemoteEngineEntry | null;
  onClose: () => void;
  onSaved: () => void;
}

interface FormValues {
  tls_enabled: boolean;
  ca_file?: string;
  cert_file?: string;
  key_file?: string;
  server_name?: string;
  insecure_skip_verify?: boolean;
}

export default function RemoteEngineTLSModal({
  entry,
  onClose,
  onSaved,
}: Props) {
  const [form] = Form.useForm<FormValues>();
  const [saving, setSaving] = useState(false);
  const enabled = Form.useWatch("tls_enabled", form) ?? false;

  useEffect(() => {
    if (!entry) return;
    form.setFieldsValue({
      tls_enabled: Boolean(entry.tls?.enabled),
      ca_file: entry.tls?.ca_file,
      cert_file: entry.tls?.cert_file,
      key_file: entry.tls?.key_file,
      server_name: entry.tls?.server_name,
      insecure_skip_verify: Boolean(entry.tls?.insecure_skip_verify),
    });
  }, [entry, form]);

  const submit = async () => {
    if (!entry) return;
    const values = await form.validateFields();
    setSaving(true);
    try {
      await addRemoteContainerEngine({
        label: entry.label,
        kind: entry.kind,
        endpoint: entry.endpoint,
        tls: values.tls_enabled
          ? {
              enabled: true,
              ca_file: values.ca_file?.trim() || undefined,
              cert_file: values.cert_file?.trim() || undefined,
              key_file: values.key_file?.trim() || undefined,
              server_name: values.server_name?.trim() || undefined,
              insecure_skip_verify: Boolean(values.insecure_skip_verify),
            }
          : undefined,
      });
      message.success(values.tls_enabled ? "TLS 配置已保存" : "已关闭 TLS");
      onSaved();
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存 TLS 配置失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title="远程引擎 TLS / mTLS"
      open={Boolean(entry)}
      onCancel={onClose}
      onOk={() => void submit()}
      confirmLoading={saving}
      okText="保存"
      destroyOnHidden
      width={560}
    >
      <Typography.Paragraph type="secondary">
        {entry ? `${entry.label} · ${entry.endpoint}` : ""}
        ，证书路径均指面板所在宿主机。保存后会立即用于该引擎的连接与探测。
      </Typography.Paragraph>
      <Form form={form} layout="vertical">
        <Form.Item
          name="tls_enabled"
          label="启用 TLS / mTLS"
          valuePropName="checked"
        >
          <Switch />
        </Form.Item>
        {enabled && (
          <>
            <Alert
              type="info"
              showIcon
              style={{ marginBottom: 12 }}
              message="服务端证书默认校验"
              description="CA 留空时使用系统根证书；mTLS 需同时填写客户端证书与私钥。"
            />
            <Form.Item name="ca_file" label="CA 证书路径">
              <Input placeholder="/opt/gopanel/data/tls/ca.pem" />
            </Form.Item>
            <Form.Item name="cert_file" label="客户端证书路径">
              <Input placeholder="/opt/gopanel/data/tls/cert.pem" />
            </Form.Item>
            <Form.Item name="key_file" label="客户端私钥路径">
              <Input placeholder="/opt/gopanel/data/tls/key.pem" />
            </Form.Item>
            <Form.Item
              name="server_name"
              label="服务端名称（SNI）"
              extra="证书 SAN 与端点主机不一致时填写"
            >
              <Input placeholder="docker.example.com" />
            </Form.Item>
            <Form.Item
              name="insecure_skip_verify"
              label="跳过服务端证书校验"
              valuePropName="checked"
              extra="仅排障用；开启后无法防御中间人攻击"
            >
              <Switch />
            </Form.Item>
          </>
        )}
      </Form>
    </Modal>
  );
}
