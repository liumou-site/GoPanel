/**
 * 修改管理员密码
 *
 * 密码加密契约与登录一致：表单提交前经 SM2 加密（utils/sm2.encryptPassword），
 * 后端解密后校验原密码并换盐落库；修改成功后强制退出重新登录。
 */
import { useEffect, useState } from "react";
import { Alert, Button, Card, Form, Input, Typography, message } from "antd";
import { KeyOutlined, LockOutlined, SafetyOutlined } from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { useAuth } from "@/context/AuthContext";
import { changePassword, getSM2Key } from "@/api/auth";
import type { SM2KeyInfo } from "@/types/auth/response";
import { encryptPassword } from "@/utils/sm2";
import { reportError } from "@/utils/error";

/** 与后端 minPasswordLen 保持一致 */
const MIN_PASSWORD_LEN = 6;

/** 新密码强度校验：长度 + 需同时包含字母与数字 */
function validateNewPassword(_: unknown, value: string) {
  const pass = (value || "").trim();
  if (pass.length < MIN_PASSWORD_LEN) {
    return Promise.reject(`新密码长度不能少于 ${MIN_PASSWORD_LEN} 位`);
  }
  if (!/[a-zA-Z]/.test(pass) || !/\d/.test(pass)) {
    return Promise.reject("新密码需同时包含字母与数字");
  }
  return Promise.resolve();
}

interface PasswordFormValues {
  oldPass: string; /** 原密码 */
  newPass: string; /** 新密码 */
  confirmPass: string; /** 确认新密码 */
}

export default function UserPassword() {
  const { userInfo, logout } = useAuth();
  const [form] = Form.useForm<PasswordFormValues>();
  const [sm2Key, setSm2Key] = useState<SM2KeyInfo | null>(null);
  const [submitting, setSubmitting] = useState(false);

  // 加密公钥未就绪时无法提交（与登录页一致的前置检查）
  useEffect(() => {
    getSM2Key()
      .then(setSm2Key)
      .catch((e) => message.error(reportError(e, "获取加密密钥")));
  }, []);

  const onSubmit = async (values: PasswordFormValues) => {
    if (!sm2Key) {
      message.error("加密公钥未加载，请稍后重试");
      return;
    }
    setSubmitting(true);
    try {
      // 两个密码字段分别加密（与登录相同的 SM2 契约，防止明文上送）
      const oldEncrypted = encryptPassword(
        values.oldPass,
        sm2Key.publicKey,
        sm2Key.envKey,
      );
      const newEncrypted = encryptPassword(
        values.newPass,
        sm2Key.publicKey,
        sm2Key.envKey,
      );
      await changePassword(oldEncrypted, newEncrypted);
      message.success("密码修改成功，请使用新密码重新登录");
      // 退出重新登录（logout 内部会跳转登录页）
      logout();
    } catch (e) {
      message.error(reportError(e, "修改密码失败") || "修改密码失败");
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div>
      <PageTitle title="修改密码" />
      <Card style={{ maxWidth: 520 }}>
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 20 }}
          message={`当前账号：${userInfo.username || "管理员"}`}
          description="修改成功后将退出登录，请使用新密码重新登录面板。密码经 SM2 加密传输，服务端不保存明文。"
        />
        <Form<PasswordFormValues>
          form={form}
          layout="vertical"
          onFinish={onSubmit}
          autoComplete="new-password"
        >
          <Form.Item
            name="oldPass"
            label="原密码"
            rules={[{ required: true, message: "请输入原密码" }]}
          >
            <Input.Password
              prefix={<LockOutlined />}
              placeholder="请输入当前密码"
            />
          </Form.Item>
          <Form.Item
            name="newPass"
            label="新密码"
            dependencies={["oldPass"]}
            rules={[
              { required: true, message: "请输入新密码" },
              { validator: validateNewPassword },
              ({ getFieldValue }) => ({
                validator(_, value) {
                  const oldPass = getFieldValue("oldPass");
                  if (!value || !oldPass || value !== oldPass) {
                    return Promise.resolve();
                  }
                  return Promise.reject(new Error("新密码不能与原密码相同"));
                },
              }),
            ]}
            extra={
              <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                至少 6 位，需同时包含字母与数字
              </Typography.Text>
            }
          >
            <Input.Password
              prefix={<KeyOutlined />}
              placeholder="请输入新密码"
            />
          </Form.Item>
          <Form.Item
            name="confirmPass"
            label="确认新密码"
            dependencies={["newPass"]}
            rules={[
              { required: true, message: "请再次输入新密码" },
              ({ getFieldValue }) => ({
                validator(_, value) {
                  if (!value || value === getFieldValue("newPass")) {
                    return Promise.resolve();
                  }
                  return Promise.reject(new Error("两次输入的密码不一致"));
                },
              }),
            ]}
          >
            <Input.Password
              prefix={<SafetyOutlined />}
              placeholder="请再次输入新密码"
            />
          </Form.Item>
          <Form.Item style={{ marginBottom: 0 }}>
            <Button
              type="primary"
              htmlType="submit"
              loading={submitting}
              disabled={!sm2Key}
            >
              确认修改
            </Button>
          </Form.Item>
        </Form>
      </Card>
    </div>
  );
}
