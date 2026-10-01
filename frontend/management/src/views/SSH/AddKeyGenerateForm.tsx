/** 新增 SSH 公钥 — 在线生成密钥对表单与结果展示 */

import {
  Alert,
  Button,
  Form,
  Input,
  InputNumber,
  Select,
  Space,
  Typography,
} from "antd";
import { CopyOutlined } from "@ant-design/icons";
import type { FormInstance } from "antd";
import type { SSHGeneratedKey } from "@/types/ssh/response";

export interface GenerateForm {
  type: string; /** 密钥类型（ed25519/rsa/ecdsa） */
  bits?: number; /** 密钥长度（可选，Ed25519 固定 256） */
  comment?: string; /** 密钥备注（可选） */
  user: string; /** 目标系统用户名 */
}

const typeOptions = [
  { value: "ed25519", label: "Ed25519（推荐）" },
  { value: "rsa", label: "RSA" },
  { value: "ecdsa", label: "ECDSA" },
];

interface AddKeyGenerateFormProps {
  form: FormInstance<GenerateForm>; /** 父组件传入的表单实例（必填） */
  generated: SSHGeneratedKey | null; /** 已生成的密钥对结果（必填，null 表示未生成） */
  onCopy: (text: string, label: string) => void; /** 复制文本回调（必填） */
}

export default function AddKeyGenerateForm({
  form,
  generated,
  onCopy,
}: AddKeyGenerateFormProps) {
  return (
    <>
      <Form
        form={form}
        layout="vertical"
        initialValues={{ type: "ed25519", user: "root", bits: undefined }}
      >
        <Space wrap>
          <Form.Item name="type" label="密钥类型">
            <Select options={typeOptions} style={{ width: 180 }} />
          </Form.Item>
          <Form.Item
            name="bits"
            label="长度"
            tooltip="RSA 支持 2048~8192，ECDSA 支持 256/384/521，Ed25519 固定 256"
          >
            <InputNumber min={256} max={8192} step={128} placeholder="默认" />
          </Form.Item>
          <Form.Item name="comment" label="备注">
            <Input placeholder="例如 gopanel-key" style={{ width: 200 }} />
          </Form.Item>
          <Form.Item name="user" label="目标用户">
            <Input placeholder="root" style={{ width: 140 }} />
          </Form.Item>
        </Space>
      </Form>
      {generated && (
        <>
          <Alert
            type="warning"
            showIcon
            className="ssh-alert"
            message="请立即复制并保存私钥"
            description="私钥仅在本次生成后展示，不会保存到服务器。保存后可使用该私钥连接服务器。"
          />
          <Typography.Text strong>私钥</Typography.Text>
          <div className="ssh-key-block">{generated.private_key}</div>
          <Space style={{ margin: "8px 0 16px" }}>
            <Button
              size="small"
              icon={<CopyOutlined />}
              onClick={() => onCopy(generated.private_key, "私钥")}
            >
              复制私钥
            </Button>
          </Space>
          <Typography.Text strong>公钥 / 指纹</Typography.Text>
          <div className="ssh-key-block">{generated.public_key}</div>
          <Space style={{ marginTop: 8 }}>
            <Button
              size="small"
              icon={<CopyOutlined />}
              onClick={() => onCopy(generated.public_key, "公钥")}
            >
              复制公钥
            </Button>
            <Typography.Text type="secondary" className="ssh-mono">
              {generated.fingerprint}
            </Typography.Text>
          </Space>
        </>
      )}
    </>
  );
}
