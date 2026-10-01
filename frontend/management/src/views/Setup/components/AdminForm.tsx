/** 管理员账号设置表单 */

import { Button, Form, Input } from "antd";
import { validatePassword, validateUsername } from "@/utils/credential";

interface AdminFormProps {
  loading: boolean; /** 提交中状态（必填） */
  onFinish: (
    values: Record<string, unknown>,
  ) => void; /** 表单提交完成回调（必填） */
}

export default function AdminForm({ loading, onFinish }: AdminFormProps) {
  return (
    <Form onFinish={onFinish} size="large">
      <Form.Item
        name="admin_user"
        rules={[
          {
            validator: (_, value) => {
              const err = validateUsername(value);
              return err ? Promise.reject(new Error(err)) : Promise.resolve();
            },
          },
        ]}
        extra="支持纯字母、数字及其混排，可使用 _ - . @"
      >
        <Input placeholder="管理员用户名" autoComplete="username" />
      </Form.Item>
      <Form.Item
        name="admin_pass"
        rules={[
          {
            validator: (_, value) => {
              const err = validatePassword(value);
              return err ? Promise.reject(new Error(err)) : Promise.resolve();
            },
          },
        ]}
        extra="至少 8 位，且需包含字母、数字、符号中的至少两类"
      >
        <Input.Password placeholder="管理员密码" autoComplete="new-password" />
      </Form.Item>
      <Button type="primary" htmlType="submit" block loading={loading}>
        开始安装
      </Button>
    </Form>
  );
}
