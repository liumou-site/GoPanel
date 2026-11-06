/**
 * 备份账号表单弹窗（新增 / 编辑 S3 账号，凭据留空 = 保持不变）。
 */
import { useEffect, useState } from "react";
import { Form, Input, Modal, Switch, message } from "antd";
import { reportError } from "@/utils/error";
import {
  createBackupAccount,
  testBackupAccountForm,
  updateBackupAccount,
} from "@/api/backup";
import type { AccountPayload } from "@/types/backup/request";
import type { BackupAccount } from "@/types/backup/response";

interface AccountFormModalProps {
  open: boolean;
  account: BackupAccount | null;
  onClose: () => void;
  onSaved: () => void;
}

interface FormValues {
  name: string;
  endpoint: string;
  region: string;
  bucket: string;
  root_path: string;
  access_key: string;
  secret_key: string;
  path_style: boolean;
  remark: string;
}

export default function AccountFormModal({
  open,
  account,
  onClose,
  onSaved,
}: AccountFormModalProps) {
  const [form] = Form.useForm<FormValues>();
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);

  useEffect(() => {
    if (!open) return;
    if (account) {
      form.setFieldsValue({
        name: account.name,
        endpoint: account.endpoint,
        region: account.region,
        bucket: account.bucket,
        root_path: account.root_path,
        access_key: "",
        secret_key: "",
        path_style: account.path_style,
        remark: account.remark,
      });
    } else {
      form.resetFields();
    }
  }, [open, account, form]);

  const buildPayload = (values: FormValues): AccountPayload => ({
    name: values.name.trim(),
    type: "S3",
    endpoint: values.endpoint?.trim(),
    region: values.region?.trim(),
    bucket: values.bucket?.trim(),
    root_path: values.root_path?.trim(),
    access_key: values.access_key || undefined,
    secret_key: values.secret_key || undefined,
    path_style: values.path_style,
    remark: values.remark?.trim(),
  });

  const handleTest = async () => {
    const values = await form.validateFields();
    setTesting(true);
    try {
      const result = await testBackupAccountForm(buildPayload(values));
      if (result.ok) {
        message.success(result.message);
      } else {
        message.error(result.message);
      }
    } catch (err) {
      message.error(reportError(err, "测试连通性"));
    } finally {
      setTesting(false);
    }
  };

  const submit = async () => {
    const values = await form.validateFields();
    setSaving(true);
    try {
      if (account) {
        await updateBackupAccount(account.id, buildPayload(values));
        message.success("账号已更新");
      } else {
        await createBackupAccount(buildPayload(values));
        message.success("账号已创建");
      }
      form.resetFields();
      onSaved();
      onClose();
    } catch (err) {
      message.error(reportError(err, "保存备份账号"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={account ? "编辑备份账号" : "新增 S3 备份账号"}
      open={open}
      onCancel={() => {
        form.resetFields();
        onClose();
      }}
      okText={account ? "保存" : "创建"}
      confirmLoading={saving}
      onOk={() => void submit()}
    >
      <Form form={form} layout="vertical">
        <Form.Item
          name="name"
          label="账号名称"
          rules={[{ required: true, message: "请输入账号名称" }]}
        >
          <Input placeholder="如：minio-backup" maxLength={120} />
        </Form.Item>
        <Form.Item
          name="endpoint"
          label="Endpoint"
          tooltip="S3 兼容地址（含端口），如 minio.example.com:9000；COS / OSS 填对应兼容端点"
          rules={[{ required: true, message: "请输入 Endpoint" }]}
        >
          <Input placeholder="minio.example.com:9000" />
        </Form.Item>
        <Form.Item name="region" label="Region">
          <Input placeholder="可留空" />
        </Form.Item>
        <Form.Item
          name="bucket"
          label="Bucket"
          rules={[{ required: true, message: "请输入 Bucket" }]}
        >
          <Input placeholder="bucket 名称" />
        </Form.Item>
        <Form.Item name="root_path" label="根路径前缀">
          <Input placeholder="如 backup/gopanel（可留空）" />
        </Form.Item>
        <Form.Item
          name="access_key"
          label="AccessKey"
          rules={
            account ? [] : [{ required: true, message: "请输入 AccessKey" }]
          }
          extra={account ? "编辑时留空表示保持不变" : undefined}
        >
          <Input.Password
            placeholder={account?.access_key_masked || "AccessKey ID"}
          />
        </Form.Item>
        <Form.Item
          name="secret_key"
          label="SecretKey"
          rules={
            account ? [] : [{ required: true, message: "请输入 SecretKey" }]
          }
          extra={account ? "编辑时留空表示保持不变" : undefined}
        >
          <Input.Password placeholder="••••" />
        </Form.Item>
        <Form.Item
          name="path_style"
          label="Path-Style 寻址"
          valuePropName="checked"
          tooltip="MinIO / 自建网关通常开启；COS / OSS / AWS 关闭"
        >
          <Switch />
        </Form.Item>
        <Form.Item name="remark" label="备注">
          <Input maxLength={255} />
        </Form.Item>
        <button
          type="button"
          className="backup-ghost-btn"
          disabled={testing}
          onClick={() => void handleTest()}
        >
          {testing ? "测试中…" : "测试连通性"}
        </button>
      </Form>
    </Modal>
  );
}
