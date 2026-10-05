/**
 * 创建 SSH 私钥弹窗（对齐 1Panel 密钥创建设计）
 *
 * 三种创建方式：自动生成（在线生成密钥对，可设口令加密）、
 * 手动输入（粘贴 PEM 私钥，可选附公钥）、文件上传（读取私钥文件内容）。
 * 名称保存为 ~/.ssh/ 下的文件名（系统本身可命名，名称即文件名）；
 * 描述写入公钥 comment，在列表「描述」列回显。
 * 自动生成的私钥内容仅在本次响应中完整返回，提醒立即备份。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Form,
  Input,
  Modal,
  Radio,
  Select,
  Space,
  Switch,
  Tag,
  Typography,
  Upload,
  message,
} from "antd";
import {
  CopyOutlined,
  DownloadOutlined,
  UploadOutlined,
} from "@ant-design/icons";
import { createSSHPrivateKey, importSSHPrivateKey } from "@/api/ssh";
import type { SSHPrivateKeyCreateResult } from "@/types/ssh/response";
import { copyToClipboard } from "@/utils/clipboard";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import "./ssh.css";

export interface CreatePrivateKeyForm {
  name: string;
  type: string;
  bits?: number;
  passphrase?: string;
  comment?: string;
  install_public_key: boolean;
}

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

/** 已选文件摘要（名称 + 大小） */
function fileInfo(file: File): string {
  return `${file.name}（${(file.size / 1024).toFixed(1)} KB）`;
}

interface Props {
  open: boolean;
  onCancel: () => void;
  onSuccess: () => void;
}

type CreateMode = "generate" | "paste" | "upload";

export default function CreatePrivateKeyModal({
  open,
  onCancel,
  onSuccess,
}: Props) {
  const [form] = Form.useForm<CreatePrivateKeyForm>();
  const type = Form.useWatch("type", form) ?? "ed25519";
  const [mode, setMode] = useState<CreateMode>("generate");
  const [submitting, setSubmitting] = useState(false);
  const [created, setCreated] = useState<SSHPrivateKeyCreateResult | null>(
    null,
  );
  const [createdPass, setCreatedPass] = useState("");
  // 手动输入 / 文件上传的内容（不进表单，避免与 mode 切换互相干扰）
  const [privText, setPrivText] = useState("");
  const [pubText, setPubText] = useState("");
  const [privFile, setPrivFile] = useState<string>("");
  const [pubFile, setPubFile] = useState<string>("");

  const reset = () => {
    setCreated(null);
    setCreatedPass("");
    setMode("generate");
    setPrivText("");
    setPubText("");
    setPrivFile("");
    setPubFile("");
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

  const readFileText = async (
    file: File,
    setter: (v: string) => void,
    nameSetter: (v: string) => void,
  ) => {
    try {
      const text = await file.text();
      setter(text);
      nameSetter(fileInfo(file));
    } catch (err) {
      message.error(reportError(err, "读取文件失败"));
    }
    return false; // 阻止 antd Upload 自动上传
  };

  const submit = async () => {
    let values: CreatePrivateKeyForm;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSubmitting(true);
    try {
      if (mode === "generate") {
        const res = await createSSHPrivateKey(values);
        setCreatedPass(values.passphrase || "");
        setCreated(res);
        message.success("私钥已保存到服务器，请立即下载备份");
      } else {
        if (!privText.trim()) {
          message.warning("请填写或选择私钥内容");
          setSubmitting(false);
          return;
        }
        await importSSHPrivateKey({
          name: values.name,
          private_key: privText,
          public_key: pubText.trim() || undefined,
          comment: values.comment,
          install_public_key: values.install_public_key,
        });
        message.success("私钥已导入");
      }
      onSuccess();
    } catch (err) {
      message.error(
        reportError(err, mode === "generate" ? "创建私钥失败" : "导入私钥失败"),
      );
    } finally {
      setSubmitting(false);
    }
  };

  const bitsOptions = type === "rsa" ? rsaBits : ecdsaBits;

  /** 文件上传方式的已选状态展示 */
  const pickedFile = (name: string, clear: () => void) =>
    name ? (
      <Space size={4}>
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          {name}
        </Typography.Text>
        <Button type="link" size="small" onClick={clear}>
          清除
        </Button>
      </Space>
    ) : null;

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
                确认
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
            description={`私钥已保存到 ${created.item.path}，默认不展示密钥内容，可通过复制 / 下载按钮备份；请务必备份一份到本地。`}
          />
          <table className="ssh-keyinfo-table">
            <tbody>
              <tr>
                <td className="ssh-keyinfo-label">密码</td>
                <td className="ssh-keyinfo-value">
                  {createdPass ? (
                    <Tag color="orange">已设置口令（请妥善保存口令）</Tag>
                  ) : (
                    "-"
                  )}
                </td>
              </tr>
              <tr>
                <td className="ssh-keyinfo-label">公钥</td>
                <td className="ssh-keyinfo-value">
                  <Space size={4}>
                    <Button
                      size="small"
                      icon={<CopyOutlined />}
                      onClick={() => copy(created.key.public_key, "公钥")}
                    >
                      复制
                    </Button>
                    <Button
                      size="small"
                      icon={<DownloadOutlined />}
                      onClick={() =>
                        download(
                          created.key.public_key,
                          `${created.item.name}.pub`,
                        )
                      }
                    >
                      下载
                    </Button>
                  </Space>
                </td>
              </tr>
              <tr>
                <td className="ssh-keyinfo-label">私钥</td>
                <td className="ssh-keyinfo-value">
                  <Space size={4}>
                    <Button
                      size="small"
                      icon={<CopyOutlined />}
                      onClick={() => copy(created.key.private_key, "私钥")}
                    >
                      复制
                    </Button>
                    <Button
                      size="small"
                      icon={<DownloadOutlined />}
                      onClick={() =>
                        download(created.key.private_key, created.item.name)
                      }
                    >
                      下载
                    </Button>
                  </Space>
                </td>
              </tr>
            </tbody>
          </table>
        </>
      ) : (
        <Form
          form={form}
          layout="vertical"
          initialValues={{ type: "ed25519", install_public_key: false }}
        >
          <Form.Item
            name="name"
            label="名称"
            required
            rules={[
              { required: true, message: "请填写私钥名称" },
              {
                pattern: /^[A-Za-z0-9._-]+$/,
                message: "仅允许字母数字与 _ - .",
              },
            ]}
            tooltip="保存为 ~/.ssh/ 下的文件名，系统以文件名标识密钥"
          >
            <Input placeholder="例如 id_ed25519_panel" style={{ width: 320 }} />
          </Form.Item>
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
                label="密码"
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
                onClick={() =>
                  form.setFieldValue("passphrase", randomPassphrase())
                }
              >
                随机密码
              </Button>
            </Space>
          )}
          <Form.Item label="创建方式">
            <Radio.Group
              value={mode}
              onChange={(e) => setMode(e.target.value as CreateMode)}
            >
              <Radio.Button value="generate">自动生成</Radio.Button>
              <Radio.Button value="paste">手动输入</Radio.Button>
              <Radio.Button value="upload">文件上传</Radio.Button>
            </Radio.Group>
          </Form.Item>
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
            </>
          )}
          {mode === "upload" && (
            <Space wrap size={16} align="start">
              <Form.Item label="私钥文件" required>
                <Upload
                  showUploadList={false}
                  beforeUpload={(file) =>
                    readFileText(file, setPrivText, setPrivFile)
                  }
                >
                  <Button icon={<UploadOutlined />}>选择私钥文件</Button>
                </Upload>
              </Form.Item>
              <Form.Item label="公钥文件（可选）">
                <Upload
                  showUploadList={false}
                  beforeUpload={(file) =>
                    readFileText(file, setPubText, setPubFile)
                  }
                >
                  <Button icon={<UploadOutlined />}>选择公钥文件</Button>
                </Upload>
              </Form.Item>
            </Space>
          )}
          {mode === "upload" && (
            <>
              {pickedFile(privFile, () => {
                setPrivFile("");
                setPrivText("");
              })}
              {pickedFile(pubFile, () => {
                setPubFile("");
                setPubText("");
              })}
            </>
          )}
          <Form.Item name="comment" label="描述">
            <Input placeholder="例如 面板终端专用" style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            name="install_public_key"
            label="写入 authorized_keys"
            valuePropName="checked"
            tooltip="创建 / 导入后自动把对应公钥追加到目标用户的 authorized_keys，允许使用该私钥登录"
          >
            <Switch checkedChildren="开启" unCheckedChildren="关闭" />
          </Form.Item>
        </Form>
      )}
    </Modal>
  );
}
