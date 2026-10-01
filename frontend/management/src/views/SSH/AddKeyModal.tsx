/**
 * 新增 SSH 公钥弹窗
 *
 * 两种方式：
 * - 导入：粘贴已有公钥（支持 ssh-ed25519 / ssh-rsa / ecdsa-sha2-* 及注释行）
 * - 生成：在线生成密钥对，复制私钥后应用（私钥仅展示一次，不落盘）
 */
import { useState } from "react";
import { Button, Form, Modal, Radio, message } from "antd";
import { addSSHKey, generateSSHKey } from "@/api/ssh";
import type { SSHGeneratedKey } from "@/types/ssh/response";
import { reportError } from "@/utils/error";
import { copyToClipboard } from "@/utils/clipboard";
import AddKeyImportForm, { type ImportForm } from "./AddKeyImportForm";
import AddKeyGenerateForm, { type GenerateForm } from "./AddKeyGenerateForm";
import "./ssh.css";

interface Props {
  open: boolean; /** 弹窗是否打开（必填） */
  onCancel: () => void; /** 取消回调（必填） */
  onSuccess: () => void; /** 添加成功回调（必填） */
}

export default function AddKeyModal({ open, onCancel, onSuccess }: Props) {
  const [mode, setMode] = useState<"import" | "generate">("import");
  const [importForm] = Form.useForm<ImportForm>();
  const [genForm] = Form.useForm<GenerateForm>();
  const [submitting, setSubmitting] = useState(false);
  const [generated, setGenerated] = useState<SSHGeneratedKey | null>(null);

  const reset = () => {
    setMode("import");
    setGenerated(null);
    importForm.resetFields();
    genForm.resetFields();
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

  /** 校验表单；失败时返回 null（校验提示已由 antd 展示） */
  const validate = async <T,>(form: {
    validateFields: () => Promise<T>;
  }): Promise<T | null> => {
    try {
      return await form.validateFields();
    } catch {
      return null;
    }
  };

  /** 导入模式：校验公钥并写入 authorized_keys */
  const submitImport = async () => {
    const values = await validate(importForm);
    if (!values) return;
    setSubmitting(true);
    try {
      await addSSHKey(values.user, values.public_key);
      message.success("公钥已添加");
      reset();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加公钥失败"));
    } finally {
      setSubmitting(false);
    }
  };

  /** 生成模式：生成密钥对（不落盘） */
  const doGenerate = async () => {
    const values = await validate(genForm);
    if (!values) return;
    setSubmitting(true);
    try {
      const res = await generateSSHKey(values);
      setGenerated(res.key);
      message.success("密钥对已生成，请先复制并妥善保存私钥");
    } catch (err) {
      message.error(reportError(err, "生成密钥对失败"));
    } finally {
      setSubmitting(false);
    }
  };

  /** 生成后：把公钥写入 authorized_keys */
  const applyGenerated = async () => {
    if (!generated) return;
    const user = (genForm.getFieldValue("user") as string) || "root";
    setSubmitting(true);
    try {
      await addSSHKey(user, generated.public_key);
      message.success("公钥已添加到 authorized_keys");
      reset();
      onSuccess();
    } catch (err) {
      message.error(reportError(err, "添加公钥失败"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Modal
      open={open}
      title="新增 SSH 公钥"
      width={720}
      onCancel={close}
      footer={
        mode === "import"
          ? [
              <Button key="cancel" onClick={close}>
                取消
              </Button>,
              <Button
                key="ok"
                type="primary"
                loading={submitting}
                onClick={submitImport}
              >
                添加
              </Button>,
            ]
          : [
              <Button key="cancel" onClick={close}>
                关闭
              </Button>,
              <Button key="gen" loading={submitting} onClick={doGenerate}>
                生成密钥对
              </Button>,
              <Button
                key="apply"
                type="primary"
                disabled={!generated}
                loading={submitting}
                onClick={applyGenerated}
              >
                添加到 authorized_keys
              </Button>,
            ]
      }
    >
      <Radio.Group
        value={mode}
        onChange={(e) => setMode(e.target.value)}
        style={{ marginBottom: 16 }}
        options={[
          { value: "import", label: "导入已有公钥" },
          { value: "generate", label: "在线生成密钥对" },
        ]}
        optionType="button"
      />
      {mode === "import" ? (
        <AddKeyImportForm form={importForm} />
      ) : (
        <AddKeyGenerateForm
          form={genForm}
          generated={generated}
          onCopy={copy}
        />
      )}
    </Modal>
  );
}
