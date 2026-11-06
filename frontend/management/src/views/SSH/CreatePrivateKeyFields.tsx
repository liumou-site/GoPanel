/**
 * 创建私钥弹窗的表单字段区：生成参数、手动输入、文件上传三种方式的输入项。
 * 从 CreatePrivateKeyModal.tsx 拆出（单文件 ≤ 300 行门禁）。
 */
import { Button, Form, Input, Select, Space, Typography, Upload } from "antd";
import type { FormInstance } from "antd";
import { UploadOutlined } from "@ant-design/icons";
import type { CreatePrivateKeyForm } from "./CreatePrivateKeyModal";

export type CreateMode = "generate" | "paste" | "upload";

const typeOptions = [
  { value: "ed25519", label: "ED25519（推荐）" },
  { value: "rsa", label: "RSA" },
  { value: "ecdsa", label: "ECDSA" },
];

const rsaBits = [2048, 3072, 4096, 8192].map((v) => ({ value: v, label: v }));
const ecdsaBits = [256, 384, 521].map((v) => ({ value: v, label: v }));

/** 随机口令（浏览器 CSPRNG，20 位字母数字） */
function randomPassphrase(): string {
  const arr = new Uint8Array(24);
  crypto.getRandomValues(arr);
  return (
    btoa(String.fromCharCode(...arr))
      .replace(/[^a-zA-Z0-9]/g, "")
      .slice(0, 20) || "gopanel-rand-key"
  );
}

interface Props {
  form: FormInstance<CreatePrivateKeyForm>;
  mode: CreateMode;
  type: string;
  privText: string;
  setPrivText: (v: string) => void;
  pubText: string;
  setPubText: (v: string) => void;
  privFile: string;
  pubFile: string;
  onClearPrivFile: () => void;
  onClearPubFile: () => void;
  /** 读取上传文件；target 决定写入私钥还是公钥字段（返回 false 阻止 antd 自动上传） */
  onPickFile: (
    file: File,
    target: "priv" | "pub",
  ) => boolean | Promise<boolean>;
}

/** 文件上传方式的已选状态展示 */
function pickedFile(name: string, clear: () => void) {
  if (!name) return null;
  return (
    <Space size={4}>
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {name}
      </Typography.Text>
      <Button type="link" size="small" onClick={clear}>
        清除
      </Button>
    </Space>
  );
}

export default function CreatePrivateKeyFields({
  form,
  mode,
  type,
  privText,
  setPrivText,
  pubText,
  setPubText,
  privFile,
  pubFile,
  onClearPrivFile,
  onClearPubFile,
  onPickFile,
}: Props) {
  const bitsOptions = type === "rsa" ? rsaBits : ecdsaBits;
  // 手动输入 / 文件上传的可选口令：私钥已加密时填写，面板托管后可在详情中查看与复制
  const importPassphraseField = (
    <Form.Item
      name="passphrase"
      label="口令"
      tooltip="私钥文件已设置口令时填写；面板会加密托管该口令，之后可在密钥详情中查看与复制。私钥未加密时留空"
    >
      <Input.Password
        placeholder="私钥已加密时填写，未加密留空"
        style={{ width: 320 }}
        autoComplete="new-password"
      />
    </Form.Item>
  );
  return (
    <>
      {mode === "generate" && (
        <Space wrap size={16}>
          <Form.Item name="type" label="加密方式" required>
            <Select options={typeOptions} style={{ width: 200 }} />
          </Form.Item>
          {(type === "rsa" || type === "ecdsa") && (
            <Form.Item
              name="bits"
              label="长度"
              tooltip="RSA 支持 2048~8192，ECDSA 支持 256/384/521"
            >
              <Select
                options={bitsOptions}
                placeholder="默认"
                style={{ width: 120 }}
                allowClear
              />
            </Form.Item>
          )}
          <Form.Item
            name="passphrase"
            label="口令"
            tooltip="私钥口令：使用私钥时需输入；留空则不加密"
          >
            <Input.Password
              placeholder="留空则不加密"
              style={{ width: 220 }}
              autoComplete="new-password"
            />
          </Form.Item>
          <Button
            style={{ marginTop: 32 }}
            onClick={() => form.setFieldValue("passphrase", randomPassphrase())}
          >
            随机口令
          </Button>
        </Space>
      )}
      {mode === "paste" && (
        <>
          <Form.Item
            required
            label="私钥内容"
            validateStatus={privText.trim() ? "success" : undefined}
          >
            <Input.TextArea
              rows={6}
              value={privText}
              onChange={(e) => setPrivText(e.target.value)}
              placeholder="-----BEGIN OPENSSH PRIVATE KEY-----"
              className="ssh-mono"
            />
          </Form.Item>
          <Form.Item label="公钥内容（可选，未提供时自动从私钥派生）">
            <Input.TextArea
              rows={2}
              value={pubText}
              onChange={(e) => setPubText(e.target.value)}
              placeholder="ssh-ed25519 AAAA... 备注"
              className="ssh-mono"
            />
          </Form.Item>
          {importPassphraseField}
        </>
      )}
      {mode === "upload" && (
        <>
          <Space wrap size={16} align="start">
            <Form.Item label="私钥文件" required>
              <Upload
                showUploadList={false}
                beforeUpload={(file) => onPickFile(file, "priv")}
              >
                <Button icon={<UploadOutlined />}>选择私钥文件</Button>
              </Upload>
            </Form.Item>
            <Form.Item label="公钥文件（可选）">
              <Upload
                showUploadList={false}
                beforeUpload={(file) => onPickFile(file, "pub")}
              >
                <Button icon={<UploadOutlined />}>选择公钥文件</Button>
              </Upload>
            </Form.Item>
          </Space>
          {pickedFile(privFile, onClearPrivFile)}
          {pickedFile(pubFile, onClearPubFile)}
          {importPassphraseField}
        </>
      )}
    </>
  );
}
