/**
 * 创建 SSH 私钥弹窗（对齐 1Panel 密钥创建设计）
 *
 * 三种创建方式：自动生成（在线生成密钥对，可设口令加密）、
 * 手动输入（粘贴 PEM 私钥，可选附公钥）、文件上传（读取私钥文件内容）。
 * 名称保存为 ~/.ssh/ 下的文件名（系统本身可命名，名称即文件名）；
 * 描述写入公钥 comment，在列表「描述」列回显。
 * 自动生成的私钥内容仅在本次响应中完整返回，提醒立即备份；
 * 口令由面板加密托管，之后可在「密钥详情」中查看与复制。
 *
 * 结果面板 / 表单字段拆到同目录 CreatePrivateKeyResult / CreatePrivateKeyFields
 * （单文件 ≤ 300 行门禁）。
 */
import { useState } from "react";
import { Button, Form, Input, Modal, Radio, Switch, message } from "antd";
import { createSSHPrivateKey, importSSHPrivateKey } from "@/api/ssh";
import type { SSHPrivateKeyCreateResult } from "@/types/ssh/response";
import { copyToClipboard } from "@/utils/clipboard";
import { downloadBlob } from "@/utils/format";
import { reportError } from "@/utils/error";
import CreatePrivateKeyResult from "./CreatePrivateKeyResult";
import CreatePrivateKeyFields, {
  type CreateMode,
} from "./CreatePrivateKeyFields";
import "./ssh.css";

export interface CreatePrivateKeyForm {
  name: string;
  type: string;
  bits?: number;
  passphrase?: string;
  comment?: string;
  install_public_key: boolean;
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

  /** 读取上传文件写入私钥 / 公钥内容，并记录文件名摘要 */
  const readFileText = async (file: File, target: "priv" | "pub") => {
    try {
      const text = await file.text();
      if (target === "priv") {
        setPrivText(text);
        setPrivFile(fileInfo(file));
      } else {
        setPubText(text);
        setPubFile(fileInfo(file));
      }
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
          passphrase: values.passphrase || undefined,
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
        <CreatePrivateKeyResult
          created={created}
          createdPass={createdPass}
          onCopy={copy}
          onDownload={download}
        />
      ) : (
        <Form
          form={form}
          layout="vertical"
          initialValues={{ type: "ed25519", install_public_key: true }}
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
          <CreatePrivateKeyFields
            form={form}
            mode={mode}
            type={type}
            privText={privText}
            setPrivText={setPrivText}
            pubText={pubText}
            setPubText={setPubText}
            privFile={privFile}
            pubFile={pubFile}
            onClearPrivFile={() => {
              setPrivFile("");
              setPrivText("");
            }}
            onClearPubFile={() => {
              setPubFile("");
              setPubText("");
            }}
            onPickFile={readFileText}
          />
          <Form.Item name="comment" label="描述">
            <Input placeholder="例如 面板终端专用" style={{ width: "100%" }} />
          </Form.Item>
          <Form.Item
            name="install_public_key"
            label="写入 authorized_keys"
            valuePropName="checked"
            tooltip="默认开启：创建 / 导入后自动把对应公钥追加到目标用户的 authorized_keys，使用该私钥才能通过公钥认证；关闭则只生成 .pub 文件，需自行部署到目标服务器"
          >
            <Switch checkedChildren="开启" unCheckedChildren="关闭" />
          </Form.Item>
        </Form>
      )}
    </Modal>
  );
}
