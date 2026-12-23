/**
 * AI 数据工具权限卡片：db_query（只读 SQL）、api_request（GET 面板接口）、
 * logs_view（任务/容器日志与通知）、direct_action（命令免逐条审批直接执行）
 * 与 mcp_manage（MCP 管理接口），以及外部 AI 工具（MCP）接入地址。
 * 开关默认关闭，打开后立即生效。
 */
import { useEffect, useState } from "react";
import { Card, Space, Switch, Tag, Typography, message } from "antd";
import { getAiToolSettings, saveAiToolSettings } from "@/api/ai";
import { reportError } from "@/utils/error";
import type { AiToolSettings } from "@/types/ai";

const { Text } = Typography;

type ToolSwitchField =
  | "db_query_enabled"
  | "api_query_enabled"
  | "logs_view_enabled"
  | "direct_action_enabled"
  | "mcp_manage_enabled";

export default function ToolPermissionCard() {
  const [settings, setSettings] = useState<AiToolSettings | null>(null);
  const [saving, setSaving] = useState(false);

  const reload = async () => {
    try {
      setSettings(await getAiToolSettings());
    } catch (err) {
      message.error(reportError(err, "读取数据工具权限失败"));
    }
  };

  useEffect(() => {
    void reload();
  }, []);

  const toggle = async (field: ToolSwitchField, on: boolean) => {
    setSaving(true);
    try {
      setSettings(await saveAiToolSettings({ [field]: on }));
    } catch (err) {
      message.error(reportError(err, "保存数据工具权限失败"));
      await reload();
    } finally {
      setSaving(false);
    }
  };

  const row = (
    label: string,
    field: ToolSwitchField,
    desc: string,
    warning?: boolean,
  ) => (
    <Space size={10} align="start" style={{ width: "100%" }}>
      <Switch
        size="small"
        checked={settings?.[field] ?? false}
        loading={saving}
        onChange={(on) => void toggle(field, on)}
      />
      <Space orientation="vertical" size={0}>
        <Space size={6}>
          <Text strong style={{ fontSize: 13 }}>
            {label}
          </Text>
          {warning && <Tag color="orange">高危</Tag>}
        </Space>
        <Text type="secondary" style={{ fontSize: 11 }}>
          {desc}
        </Text>
      </Space>
    </Space>
  );

  return (
    <Card size="small" title="数据工具权限（默认关闭）">
      <Space orientation="vertical" size={12} style={{ width: "100%" }}>
        {row(
          "允许 AI 查询数据库",
          "db_query_enabled",
          "只读 SQL（仅 SELECT/WITH/EXPLAIN，自动补 LIMIT，最多 200 行），用于对话内与 MCP",
        )}
        {row(
          "允许 AI 查询面板接口",
          "api_query_enabled",
          "仅 GET 读取类接口；鉴权、文件内容、终端、备份与导出下载类接口始终禁止",
        )}
        {row(
          "允许 MCP 管理面板",
          "mcp_manage_enabled",
          "开启后，具备 mcp:write 权限的 API Key 可通过 MCP 调用容器、应用商店、站点、证书、DNS、策略、任务与数据库等业务管理接口；文件、系统设置、API Key、备份与终端/导出等敏感接口始终禁止",
          true,
        )}
        {row(
          "允许 AI 查看日志与通知",
          "logs_view_enabled",
          "应用安装/后台任务日志、容器运行日志与站内通知（只读）",
        )}
        {row(
          "允许 AI 直接执行命令",
          "direct_action_enabled",
          "开启后助手给出的命令不再逐条审批、自动执行并回传结果；危险命令守卫、超时与审计照常生效",
          true,
        )}
        <div>
          <Space size={6} wrap>
            <Tag color="purple">MCP</Tag>
            <Text type="secondary" style={{ fontSize: 11 }}>
              外部 AI 工具接入地址（配合系统设置的 API Key 鉴权）
            </Text>
          </Space>
          <Text
            copyable
            style={{ fontSize: 12, display: "block", marginTop: 4 }}
          >
            {settings?.mcp_endpoint || "-"}
          </Text>
        </div>
      </Space>
    </Card>
  );
}
