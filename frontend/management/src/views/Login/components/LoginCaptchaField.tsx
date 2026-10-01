/** 登录表单验证码字段：输入框 + 可点击刷新的验证码图片 */

import { Button, Form, Input } from "antd";
import { SafetyCertificateOutlined } from "@ant-design/icons";

interface LoginCaptchaFieldProps {
  imgSrc: string; /** 验证码图片地址（必填） */
  error: string; /** 验证码加载错误信息（必填） */
  onRefresh: () => void; /** 点击刷新验证码回调（必填） */
  onImgError: () => void; /** 验证码图片加载失败回调（必填） */
}

export default function LoginCaptchaField({
  imgSrc,
  error,
  onRefresh,
  onImgError,
}: LoginCaptchaFieldProps) {
  return (
    <Form.Item
      name="code"
      rules={[{ required: true, message: "请输入验证码" }]}
    >
      <div style={{ display: "flex", gap: 8 }}>
        <Input
          prefix={<SafetyCertificateOutlined />}
          placeholder="验证码"
          maxLength={6}
          style={{ flex: 1 }}
        />
        {imgSrc ? (
          <img
            src={imgSrc}
            alt="验证码"
            onClick={onRefresh}
            onError={onImgError}
            title="点击刷新验证码"
            style={{
              height: 40,
              cursor: "pointer",
              borderRadius: 6,
              border: "1px solid var(--motrix-border)",
            }}
          />
        ) : (
          <Button
            onClick={onRefresh}
            style={{ height: 40 }}
            title="验证码不可用，点击重试"
          >
            {error || "加载验证码"}
          </Button>
        )}
      </div>
    </Form.Item>
  );
}
