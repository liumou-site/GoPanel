/** SSL 证书导入 Modal：粘贴（或读取本地文件）证书与私钥 PEM */
import { useEffect, useState } from "react";
import { Alert, Button, Form, Input, Modal, Space, Upload } from "antd";
import { UploadOutlined } from "@ant-design/icons";
import type { CertificateImportFormData } from "@/types/certificate/request";
import "./certificate.css";

interface CertificateImportFormProps {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSubmit: (
    data: CertificateImportFormData,
  ) => Promise<void>; /** 提交回调（必填） */
}

interface ImportFormValues {
  name: string;
  cert_pem: string;
  key_pem: string;
  remark?: string;
}

export default function CertificateImportForm({
  open,
  onCancel,
  onSubmit,
}: CertificateImportFormProps) {
  const [form] = Form.useForm<ImportFormValues>();
  const [submitting, setSubmitting] = useState(false);

  // 每次打开时清空上次导入内容（destroyOnHidden 只销毁 DOM，表单值仍在）
  useEffect(() => {
    if (open) {
      form.resetFields();
    }
  }, [open, form]);

  const readFileToField = (raw: File, field: "cert_pem" | "key_pem") => {
    const reader = new FileReader();
    reader.onload = () => {
      const text = String(reader.result || "").trim();
      form.setFieldValue(field, text);
      // 读取证书文件时，名称缺省取文件名（去扩展名）
      if (field === "cert_pem" && raw.name) {
        const suggested = raw.name.replace(/\.(pem|crt|cer|key)$/i, "");
        if (!form.getFieldValue("name") && suggested) {
          form.setFieldValue("name", suggested);
        }
      }
    };
    reader.readAsText(raw);
  };

  const handleOk = async () => {
    const values = await form.validateFields();
    setSubmitting(true);
    try {
      await onSubmit({
        name: values.name.trim(),
        cert_pem: values.cert_pem.trim(),
        key_pem: values.key_pem.trim(),
        remark: values.remark,
      });
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      title="导入证书"
      open={open}
      onCancel={onCancel}
      onOk={handleOk}
      destroyOnHidden
      width={680}
      confirmLoading={submitting}
      okText="导入"
    >
      <Form form={form} layout="vertical" style={{ marginTop: 16 }}>
        <Form.Item
          label="证书名称"
          name="name"
          rules={[{ required: true, message: "请输入证书名称" }]}
          tooltip="名称唯一，作为导出文件名；读取证书文件后会自动填充"
        >
          <Input placeholder="如：blog.example.com" />
        </Form.Item>
        <Form.Item
          label={
            <Space>
              证书 PEM（支持证书链）
              <Upload
                accept=".pem,.crt,.cer,.txt"
                maxCount={1}
                showUploadList={false}
                beforeUpload={(file) => {
                  readFileToField(file, "cert_pem");
                  return false; // 仅本地读取，不上传
                }}
              >
                <Button size="small" icon={<UploadOutlined />}>
                  读取证书文件
                </Button>
              </Upload>
            </Space>
          }
          name="cert_pem"
          rules={[{ required: true, message: "请粘贴证书 PEM" }]}
        >
          <Input.TextArea
            className="cert-import-textarea"
            rows={7}
            placeholder={
              "-----BEGIN CERTIFICATE-----\n...\n-----END CERTIFICATE-----"
            }
          />
        </Form.Item>
        <Form.Item
          label={
            <Space>
              私钥 PEM
              <Upload
                accept=".pem,.key,.txt"
                maxCount={1}
                showUploadList={false}
                beforeUpload={(file) => {
                  readFileToField(file, "key_pem");
                  return false; // 仅本地读取，不上传
                }}
              >
                <Button size="small" icon={<UploadOutlined />}>
                  读取私钥文件
                </Button>
              </Upload>
            </Space>
          }
          name="key_pem"
          rules={[{ required: true, message: "请粘贴私钥 PEM" }]}
          tooltip="支持 PKCS8 / PKCS1 / EC 明文格式；证书与私钥可互换粘贴位置，导入时自动拆分并校验匹配"
        >
          <Input.TextArea
            className="cert-import-textarea"
            rows={7}
            placeholder={
              "-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----"
            }
          />
        </Form.Item>
        <Form.Item label="备注" name="remark">
          <Input.TextArea rows={2} placeholder="可选备注" />
        </Form.Item>
        <Alert
          type="info"
          showIcon
          title="导入的证书不会自动续期；证书来源将标记为「手工导入」，私钥以 0600 权限保存在面板数据目录。"
        />
      </Form>
    </Modal>
  );
}
