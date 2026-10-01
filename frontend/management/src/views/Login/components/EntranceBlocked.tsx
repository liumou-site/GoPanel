/**
 * 安全入口拦截页
 *
 * 安全入口已启用但当前地址没有随机入口段：不渲染登录表单，直接给出引导。
 * 入口路径由用户在浏览器地址栏输入，后端不会下发，也不会在本页显示。
 *
 * 页面外壳与登录页共用同一套背景：管理员配置了自定义登录背景时，
 * 拦截页同样渲染（后端已将两个背景接口加入入口白名单），避免
 * 「设置不生效」的观感——登录页与拦截页观感一致才像同一个站点。
 */
import { Alert, Card, Typography } from "antd";
import BackgroundLayer from "@/components/BackgroundLayer";
import { loginBackgroundStyle } from "@/hooks/useLogin";
import type { LoginBgInfo } from "@/types/auth/response";

interface EntranceBlockedProps {
  /** 登录背景配置（父级 useLoginOptions 拉取；null = 未配置） */
  loginBg?: LoginBgInfo | null;
  /** 背景图是否探测加载成功（外链失效等场景回退内置背景） */
  bgReady?: boolean;
}

export default function EntranceBlocked({
  loginBg,
  bgReady = false,
}: EntranceBlockedProps) {
  return (
    <div
      className="login-page"
      style={bgReady ? loginBackgroundStyle(loginBg ?? null) : undefined}
    >
      <BackgroundLayer />
      <Card style={{ width: 480 }}>
        <div style={{ textAlign: "center", marginBottom: 24 }}>
          <Typography.Title level={4} style={{ marginBottom: 4 }}>
            GoPanel 管理面板
          </Typography.Title>
          <Typography.Text type="secondary">管理入口已受保护</Typography.Text>
        </div>
        <Alert
          type="warning"
          showIcon
          message="请通过完整地址访问登录页"
          description="安全入口已启用：请在浏览器地址栏输入「站点地址/#/安全入口路径/login」访问登录页。安全入口路径不会在本页显示，请向管理员索取。"
        />
      </Card>
    </div>
  );
}
