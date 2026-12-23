/** AI 助手权限：数据工具（查库/调接口/看日志通知/直控执行/MCP 管理）与 MCP 接入配置 */
import { Card, Space, Typography } from "antd";
import PageTitle from "@/components/PageTitle";
import ToolPermissionCard from "./ToolPermissionCard";

const { Text } = Typography;

export default function AiToolsPage() {
  return (
    <div style={{ maxWidth: 720 }}>
      <PageTitle title="AI 助手权限" />
      <Card size="small" style={{ marginBottom: 16 }}>
        <Space orientation="vertical" size={4}>
          <Text type="secondary" style={{ fontSize: 12 }}>
            这里控制 AI 运维助手（对话内）与 MCP 端点能访问哪些面板数据，
            以及是否允许通过 MCP 调用业务管理接口。所有开关默认关闭；对话内
            工具只在开关开启时对模型可见，MCP 端 tools/list 也会随之透出。
          </Text>
          <Text type="secondary" style={{ fontSize: 12 }}>
            外部 AI 工具接入 MCP 前还需在「系统设置 → API Key」创建密钥；管理
            写操作需为 Key 勾选 mcp:read + mcp:write 及目标业务资源的写权限。
          </Text>
        </Space>
      </Card>
      <ToolPermissionCard />
    </div>
  );
}
