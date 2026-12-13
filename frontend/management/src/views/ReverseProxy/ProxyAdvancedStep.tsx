/**
 * 新增网站向导的第 2 步：高级功能（结构化能力 + 专家模式）。
 *
 * 能力清单已由 useProxyAdvanced 按当前部署目标引擎与站点类型过滤；
 * 本组件只负责渲染，不猜测引擎能力。无法用结构化能力覆盖的差异配置
 * 统一落到专家模式，避免把某个引擎的专属指令暴露给其它引擎。
 */
import { Collapse, Form, Input, Typography } from "antd";
import type { EngineCapability } from "@/types/manager/network/proxy";
import ProxyAdvancedFields from "./ProxyAdvancedFields";
import type { AdvancedState } from "./advancedState";
import { engineSyntaxHint, parseDeployTarget } from "./ServerMeta";

interface ProxyAdvancedStepProps {
  capabilities: EngineCapability[]; /** 当前引擎 + 类型下可用的高级能力（必填） */
  engine: string; /** 目标引擎（nginx/openresty/caddy，必填） */
  siteType: string; /** 当前站点类型（必填） */
  sslEnabled: boolean; /** SSL 是否启用（依赖 SSL 的能力据此禁用，必填） */
  advanced: AdvancedState; /** 高级配置表单态（必填） */
  onAdvancedChange: (next: AdvancedState) => void; /** 高级配置更新（必填） */
  deployTarget: string; /** 部署目标键（专家模式语法提示，必填） */
}

export default function ProxyAdvancedStep({
  capabilities,
  engine,
  siteType,
  sslEnabled,
  advanced,
  onAdvancedChange,
  deployTarget,
}: ProxyAdvancedStepProps) {
  const targetKind = parseDeployTarget(deployTarget).kind;
  const targetIsCaddy = targetKind === "caddy";
  // 只对确实属于 Caddy 子站点的场景解释能力缺席原因，避免在 OpenResty 等
  // 其它引擎下出现 Caddy 专属文案。
  const emptyText =
    targetIsCaddy && siteType === "sub_site"
      ? "Caddy 子网站与父站点共享配置块，暂不提供站点级高级功能；如需定制请使用下方专家模式。"
      : "当前部署服务与站点类型暂无可配置的高级功能，如需定制请使用下方专家模式。";
  const expertPlaceholder = targetIsCaddy
    ? "# 例：Caddy 响应头\nheader X-Powered-By gopanel"
    : targetKind === "openresty"
      ? '# 例：nginx 缓存\nlocation ~* \\.(js|css)$ {\n  expires 7d;\n}\n\n# 例：OpenResty Lua\n# header_filter_by_lua_block { ngx.header["X-Powered"] = "gopanel" }'
      : "# 例：nginx 缓存\nlocation ~* \\.(js|css)$ {\n  expires 7d;\n}";

  return (
    <>
      <Typography.Text strong style={{ display: "block", marginBottom: 8 }}>
        高级功能
      </Typography.Text>
      {capabilities.length > 0 ? (
        <ProxyAdvancedFields
          capabilities={capabilities}
          value={advanced}
          onChange={onAdvancedChange}
          engine={engine}
          siteType={siteType}
          sslEnabled={sslEnabled}
        />
      ) : (
        <Typography.Paragraph type="secondary" style={{ fontSize: 12 }}>
          {emptyText}
        </Typography.Paragraph>
      )}
      <Collapse
        size="small"
        style={{ marginBottom: 16 }}
        items={[
          {
            key: "expert",
            label: "专家模式（自定义配置片段）",
            children: (
              <Form.Item
                name="extra_config"
                style={{ marginBottom: 0 }}
                tooltip={`逐行追加进站点块内，保存后随站点配置一起下发。${engineSyntaxHint(
                  parseDeployTarget(deployTarget).kind,
                )}`}
              >
                <Input.TextArea
                  rows={8}
                  className="ssh-mono"
                  placeholder={expertPlaceholder}
                />
              </Form.Item>
            ),
          },
        ]}
      />
      <Typography.Text type="secondary" style={{ fontSize: 12 }}>
        {engineSyntaxHint(parseDeployTarget(deployTarget).kind)}
      </Typography.Text>
    </>
  );
}
