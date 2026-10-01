/**
 * 受管主机凭据字段：密码 / 私钥（可带口令）
 *
 * 校验规则随「是否记住凭据」与「新增/编辑」变化：
 * - 新增且记住：凭据必填
 * - 编辑：留空表示沿用已托管凭据
 * - 不记住：仅用于本次检测，不落库
 */
import { Form, Input } from "antd";

interface HostFormFieldsProps {
  authType: string; /** 当前认证方式（password/key，必填） */
  rememberOn: boolean; /** 是否记住凭据（必填） */
  isEdit: boolean; /** 是否为编辑模式（必填） */
}

export default function HostFormFields({
  authType,
  rememberOn,
  isEdit,
}: HostFormFieldsProps) {
  if (authType === "password") {
    return (
      <Form.Item
        label="登录密码"
        name="password"
        rules={
          rememberOn && !isEdit
            ? [{ required: true, message: "请输入登录密码" }]
            : undefined
        }
        tooltip={
          !rememberOn
            ? "仅用于本次检测，不会保存"
            : isEdit
              ? "留空表示沿用已保存的密码"
              : undefined
        }
      >
        <Input.Password
          placeholder={
            !rememberOn
              ? "仅用于检测，不保存（连接时输入）"
              : isEdit
                ? "留空不修改"
                : "登录密码"
          }
        />
      </Form.Item>
    );
  }

  return (
    <>
      <Form.Item
        label="私钥内容"
        name="private_key"
        rules={
          rememberOn && !isEdit
            ? [{ required: true, message: "请粘贴私钥" }]
            : undefined
        }
        tooltip={
          !rememberOn
            ? "仅用于本次检测，不会保存"
            : isEdit
              ? "留空表示沿用已保存的私钥"
              : "支持 OpenSSH / PEM 格式"
        }
      >
        <Input.TextArea
          rows={6}
          placeholder={
            !rememberOn
              ? "仅用于检测，不保存（连接时输入）"
              : isEdit
                ? "留空不修改"
                : "-----BEGIN OPENSSH PRIVATE KEY----- ..."
          }
        />
      </Form.Item>
      <Form.Item
        label="私钥口令"
        name="passphrase"
        tooltip={
          !rememberOn
            ? "仅用于本次检测，不会保存"
            : "私钥未加密时留空；编辑时留空表示沿用原值"
        }
      >
        <Input.Password placeholder="可选，私钥加密口令" />
      </Form.Item>
    </>
  );
}
