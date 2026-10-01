/** 外部账号（OAuth）登录按钮组 */

import { Button, Divider, Typography } from "antd";
import type { OAuthProvider } from "@/types/auth/response";

interface OAuthButtonsProps {
  providers: OAuthProvider[]; /** 可用的 OAuth 登录提供商列表（必填） */
  onLogin: (
    provider: OAuthProvider,
  ) => void; /** 点击 OAuth 登录按钮回调（必填） */
}

export default function OAuthButtons({
  providers,
  onLogin,
}: OAuthButtonsProps) {
  if (providers.length === 0) return null;
  return (
    <>
      <Divider plain style={{ margin: "8px 0 16px", fontSize: 12 }}>
        <Typography.Text type="secondary">用外部账号登录</Typography.Text>
      </Divider>
      <div
        style={{
          display: "flex",
          flexWrap: "wrap",
          gap: 8,
          justifyContent: "center",
        }}
      >
        {providers.map((p) => (
          <Button key={p.name} size="middle" onClick={() => onLogin(p)}>
            {p.title}
          </Button>
        ))}
      </div>
    </>
  );
}
