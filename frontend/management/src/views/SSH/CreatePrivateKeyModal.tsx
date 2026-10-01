/**
 * 创建 SSH 私钥弹窗
 *
 * 在线生成密钥对并把私钥保存到目标用户 ~/.ssh/<name>：
 * - 名称留空时后端自动命名（id_<type>，冲突自动递增后缀）
 * - 可选同时把公钥写入 authorized_keys
 * - 私钥内容仅在本次响应中完整返回，提醒用户立即下载/复制备份
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Switch,
  Typography,
  message,
} from "antd";
import { CopyOutlined, DownloadOutlined } from "@ant-design/icons";
import { createSSHPrivateKey } from "@/api/ssh";
import type { SSHPrivateKeyCreateResult } from "@/types/ssh/response";
import { copyToClipboard } from "@/utils/clipboard";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import "./ssh.css";

export interface CreatePrivateKeyForm {
  name?: string;
  type: string;
  bits?: number;
  comment?: string;
  install_public_key: boolean;
}

const typeOptions = [
  { value: "ed25519", label: "Ed25519（推荐）" },
  { value: "rsa", label: "RSA" },
  { value: "ecdsa", label: "ECDSA" },
];

const rsaBits = [2048, 3072, 4096, 8192].map((v) => ({ value: v, label: v }));
const ecdsaBits = [256, 384, 521].map((v) => ({ value: v, label: v }));

interface Props {
  open: boolean;
  onCancel: () => void;
  onSuccess: () => void;
}

export default function CreatePrivateKeyModal({
  open,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<CreatePrivateKeyForm>();
  const type = Form.useWatch("type", form) ?? "ed25519";
  const [submitting, setSubmitting] = useState(false);
  const [created, setCreated] = useState<SSHPrivateKeyCreateResult | null>(
    null,
  );

  const reset = () => {
    setCreated(null);
    form.resetFields();
  };

  const close = () => {
    reset();
    onCancel();
  };

  const copy = async (text: string, label: string) => {
    const ok = await copyToClipboard(text);
    if (ok) {
      message.success(`${label}已复制`);
    } else {
      message.error("复制失败，请手动选择文本复制");
    }
  };

  const download = (text: string, filename: string) => {
    downloadBlob(new Blob([text], { type: "text/plain" }), filename);
  };

  const submit = async () => {
    let values: CreatePrivateKeyForm | null = null;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    if (!values) return;
    setSubmitting(true);
    try {
      const res = await createSSHPrivateKey(values);
      setCreated(res);
      message.success("私钥已保存到服务器，请立即下载备份");
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "创建私钥失败"));
    } finally {
      setSubmitting(false);
    }
  };

  const bitsOptions = type === "rsa" ? rsaBits : ecdsaBits;

  return (
    <Modal
      open={open}
      title="创建 SSH 私钥"
      width={720}
      onCancel={close}
      footer={
        created
          ? [
              <Button key="close" type="primary" onClick={close}>
                关闭
              </Button>,
            ]
          : [
              <Button key="cancel" onClick={close}>
                取消
              </Button>,
              <Button
                key="ok"
                type="primary"
                loading={submitting}
                onClick={submit}
              >
                创建并保存
              </Button>,
            ]
      }
    >
      {created ? (
        <>
          <Alert
            type="success"
            showIcon
            className="ssh-alert"
            message="私钥已保存"
            description={`私钥已保存到 ${created.item.path}，可随时在本页查看或下载；也请务必备份一份到本地。`}
          />
          <Typography.Text strong>私钥</Typography.Text>
          <div className="ssh-key-block">{created.key.private_key}</div>
          <Space style={{ margin: "8px 0 16px" }}>
            <Button
              size="small"
              icon={<CopyOutlined />}
              onClick={() => copy(created.key.private_key, "私钥")}
            >
              复制私钥
            </Button>
            <Button
              size="small"
              icon={<DownloadOutlined />}
              onClick={() =>
                download(created.key.private_key, created.item.name)
              }
            >
              下载私钥
            </Button>
          </Space>
          <Typography.Text strong>公钥 / 指纹</Typography.Text>
          <div className="ssh-key-block">{created.key.public_key}</div>
          <Space style={{ marginTop: 8 }}>
            <Button
              size="small"
              icon={<CopyOutlined />}
              onClick={() => copy(created.key.public_key, "公钥")}
            >
              复制公钥
            </Button>
            <Typography.Text type="secondary" className="ssh-mono">
              {created.key.fingerprint}
            </Typography.Text>
          </Space>
        </>
      ) : (
        <Form
          form={form}
          layout="vertical"
          initialValues={{ type: "ed25519", install_public_key: false }}
        >
          <Space wrap>
            <Form.Item
              name="name"
              label="私钥名称"
              tooltip="保存为 ~/.ssh/ 下的文件名，仅允许字母数字与 _ - ."
            >
              <Input placeholder="留空自动命名" style={{ width: 200 }} />
            </Form.Item>
            <Form.Item name="type" label="密钥类型">
              <Select options={typeOptions} style={{ width: 180 }} />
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
            <Form.Item name="comment" label="备注">
              <Input placeholder="例如 gopanel-key" style={{ width: 200 }} />
            </Form.Item>
          </Space>
          <Form.Item
            name="install_public_key"
            label="写入 authorized_keys"
            valuePropName="checked"
            tooltip="创建后自动把对应公钥追加到目标用户的 authorized_keys，允许使用该私钥登录"
          >
            <Switch checkedChildren="开启" unCheckedChildren="关闭" />
          </Form.Item>
        </Form>
      )}
    </Modal>
  );
}
