/**
 * 验证码展示页
 * 对应 captcha/default/default.html：验证码展示 + 刷新
 *
 * 图片地址与登录页保持同一口径：先调 /api/auth/captcha 生成新的验证码ID
 * （同时写入 cookie），优先用后端内嵌的 base64 图片（data.image）渲染，
 * 缺失时回退到 captchaURL 并附带时间戳刷新。
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Card, Input, Space, Typography, message } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { getCaptchaInfo } from "@/api/auth";
import { reportError } from "@/utils/error";

export default function Default() {
  const [code, setCode] = useState("");
  const [captchaSrc, setCaptchaSrc] = useState("");

  const refreshCaptcha = useCallback(async () => {
    try {
      const info = await getCaptchaInfo();
      // 优先用后端内嵌的 base64 图片（data.image，参考 dns-go 实现），
      // 缺失时回退到 captchaURL 并附带时间戳强制刷新
      if (!info?.image && !info?.captchaURL) {
        setCaptchaSrc("");
        message.error("获取验证码失败：服务端未返回验证码图片");
        return;
      }
      setCaptchaSrc(
        info.image ||
          `${info.captchaURL}${info.captchaURL.includes("?") ? "&" : "?"}t=${Date.now()}`,
      );
    } catch (e) {
      setCaptchaSrc("");
      message.error(reportError(e, "获取验证码"));
    }
  }, []);

  useEffect(() => {
    refreshCaptcha();
  }, [refreshCaptcha]);

  return (
    <div className="login-page">
      <Card style={{ width: 360 }}>
        <div style={{ textAlign: "center", marginBottom: 16 }}>
          <Typography.Title level={4}>验证码</Typography.Title>
        </div>
        <Space.Compact style={{ width: "100%" }}>
          <Input
            placeholder="验证码"
            value={code}
            onChange={(e) => setCode(e.target.value)}
          />
          <Button icon={<ReloadOutlined />} onClick={refreshCaptcha} />
        </Space.Compact>
        <div style={{ textAlign: "center", marginTop: 16 }}>
          {captchaSrc ? (
            <img
              src={captchaSrc}
              alt="验证码"
              style={{ height: 48, cursor: "pointer" }}
              onClick={refreshCaptcha}
            />
          ) : (
            <Button onClick={refreshCaptcha}>加载验证码</Button>
          )}
        </div>
      </Card>
    </div>
  );
}
