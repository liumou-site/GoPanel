/**
 * 安全入口拦截页
 *
 * 安全入口已启用但当前地址没有随机入口段：不渲染登录表单，直接给出引导。
 * 入口路径由用户在浏览器地址栏输入，后端不会下发，也不会在本页显示。
 */
import { Alert, Card, Typography } from "antd";

export default function EntranceBlocked() {
  return (
    <div className="login-page">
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
