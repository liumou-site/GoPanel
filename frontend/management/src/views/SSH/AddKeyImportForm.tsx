/** 新增 SSH 公钥 — 导入已有公钥表单 */

import { Form, Input } from "antd";
import type { FormInstance } from "antd";

export interface ImportForm {
  user: string; /** 目标系统用户名 */
  public_key: string; /** 公钥内容 */
}

interface AddKeyImportFormProps {
  form: FormInstance<ImportForm>; /** 父组件传入的表单实例（必填） */
}

export default function AddKeyImportForm({ form }: AddKeyImportFormProps) {
  return (
    <Form form={form} layout="vertical" initialValues={{ user: "root" }}>
      <Form.Item
        name="user"
        label="目标用户"
        rules={[{ required: true, message: "请填写目标系统用户" }]}
      >
        <Input placeholder="root" />
      </Form.Item>
      <Form.Item
        name="public_key"
        label="公钥内容"
        rules={[{ required: true, message: "请粘贴公钥内容" }]}
      >
        <Input.TextArea
          rows={6}
          placeholder="ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAA... 备注"
          className="ssh-mono"
        />
      </Form.Item>
    </Form>
  );
}
