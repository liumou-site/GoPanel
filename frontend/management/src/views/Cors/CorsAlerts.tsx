/** 跨域状态提示：生效来源 + `*` 与携带凭证的冲突提醒 */

import { Alert, Card, Space, Tag } from "antd";

/** 配置生效来源展示映射 */
export const SOURCE_LABEL: Record<string, string> = {
  custom: "管理后台覆盖",
  default: "启动配置",
};

interface CorsAlertsProps {
  enabled: boolean; /** 跨域是否已启用（必填） */
  source: string; /** 配置生效来源（custom/default，必填） */
  conflict: boolean; /** 是否存在 `*` 与携带凭证冲突（必填） */
}

export default function CorsAlerts({
  enabled,
  source,
  conflict,
}: CorsAlertsProps) {
  return (
    <Card>
      <Alert
        type={enabled ? "success" : "info"}
        showIcon
        message={
          <Space>
            <span>{enabled ? "跨域已开启" : "跨域已关闭"}</span>
            <Tag color={source === "custom" ? "blue" : "default"}>
              生效来源：{SOURCE_LABEL[source] || source}
            </Tag>
          </Space>
        }
        description="生效优先级：管理后台覆盖 > 启动配置（命令行/环境变量/config.yaml > 内置默认值）。保存后立即生效，无需重启。"
      />
      {conflict && (
        <Alert
          style={{ marginTop: 12 }}
          type="warning"
          showIcon
          message="允许来源包含 * 且启用了携带凭证"
          description="浏览器会拒绝该组合；服务端将自动回显请求来源以保证可用。如需更严格的跨域控制，建议改为填写明确的来源域名。"
        />
      )}
    </Card>
  );
}
