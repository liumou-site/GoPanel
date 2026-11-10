/**
 * AI 助手「配置」视图：展示当前绑定的平台账户，并可一键切换到其他已验证账户。
 * 密钥、模型、状态与余额都来自 AI 平台资产，助手自身不再保存任何凭据。
 */
import { useState } from "react";
import {
  Alert,
  Button,
  Card,
  Empty,
  Select,
  Space,
  Tag,
  Typography,
  message,
} from "antd";
import { ReloadOutlined, ThunderboltOutlined } from "@ant-design/icons";
import { useNavigate } from "react-router-dom";
import { refreshAiAccountStatus } from "@/api/aiAssets";
import { reportError } from "@/utils/error";
import type { AiBindingState } from "./useAiBinding";

const { Text } = Typography;

const STATUS_META: Record<string, { text: string; color: string }> = {
  ok: { text: "正常", color: "green" },
  slow: { text: "较慢", color: "orange" },
  failed: { text: "失败", color: "red" },
  unknown: { text: "未检测", color: "default" },
};

interface Props {
  config: AiBindingState;
}

export default function ConfigPanel({ config }: Props) {
  const navigate = useNavigate();
  const { accounts, active, activeId, loading, switchTo, reload } = config;
  const [testing, setTesting] = useState(false);
  const [testText, setTestText] = useState("");
  const [testOk, setTestOk] = useState(true);

  const verified = accounts.filter(
    (item) => item.verified && item.enabled !== "off",
  );
  const platformNames = Array.from(
    new Set(verified.map((item) => item.platform_name)),
  );
  const options = platformNames.map((name) => ({
    label: name,
    options: verified
      .filter((item) => item.platform_name === name)
      .map((item) => {
        const status =
          STATUS_META[item.status?.health_status || "unknown"] ||
          STATUS_META.unknown;
        const balance = item.status?.has_quota
          ? `余额 ${item.status.total_available.toFixed(2)} ${item.status.currency || ""}`
          : "余额未查询";
        return {
          label: `${item.name} · ${item.model} · ${status.text} · ${balance}`,
          value: item.uuid,
        };
      }),
  }));

  const handleTest = async () => {
    if (!activeId) return;
    setTesting(true);
    try {
      const status = await refreshAiAccountStatus({
        account_uuid: activeId,
        kind: "health",
      });
      setTestOk(status.key_valid);
      setTestText(
        `${status.key_valid ? "连接正常" : "连接异常"} · ${status.response_ms}ms · ${status.message || "无附加信息"}`,
      );
      await reload();
    } catch (err) {
      message.error(reportError(err, "检测连接失败"));
    } finally {
      setTesting(false);
    }
  };

  return (
    <div style={{ display: "flex", flexDirection: "column", gap: 16 }}>
      <Alert
        type="info"
        showIcon
        message="绑定式配置"
        description="运维助手直接使用「AI 平台账户」资产中的密钥与模型。切换账户后，下一条对话立即生效。"
      />

      {active ? (
        <Card
          size="small"
          style={{
            borderRadius: 14,
            border: "1px solid rgba(37, 99, 235, 0.25)",
            background:
              "linear-gradient(135deg, rgba(37,99,235,0.08), rgba(14,165,233,0.04))",
          }}
        >
          <Space direction="vertical" size={6} style={{ width: "100%" }}>
            <Space wrap size={6}>
              <strong style={{ fontSize: 15 }}>{active.name}</strong>
              <Tag color="blue">{active.platform_name}</Tag>
              {active.verified && <Tag color="green">已验证</Tag>}
            </Space>
            <Text type="secondary">
              模型 {active.model || "未设置"} ·{" "}
              {active.key_mask || "未设置密钥"}
            </Text>
            <Space wrap size={8}>
              <Tag
                color={
                  (
                    STATUS_META[active.status?.health_status || "unknown"] ||
                    STATUS_META.unknown
                  ).color
                }
              >
                {
                  (
                    STATUS_META[active.status?.health_status || "unknown"] ||
                    STATUS_META.unknown
                  ).text
                }
              </Tag>
              <Text type="secondary">
                {active.status?.has_quota
                  ? `余额 ${active.status.total_available.toFixed(2)} ${active.status.currency || ""}`
                  : active.status?.quota_message || "余额未查询"}
              </Text>
            </Space>
          </Space>
        </Card>
      ) : (
        <Empty description="尚未绑定 AI 平台账户">
          <Button
            type="primary"
            onClick={() => navigate("/manager/ai-accounts")}
          >
            前往创建并验证账户
          </Button>
        </Empty>
      )}

      <div>
        <Text strong>切换平台账户</Text>
        <Select
          showSearch
          optionFilterProp="label"
          style={{ width: "100%", marginTop: 8 }}
          placeholder="选择已验证的 AI 平台账户"
          value={activeId || undefined}
          options={options}
          loading={loading}
          onChange={(value) => void switchTo(value)}
          notFoundContent="暂无已验证账户，请先在账户资产中完成连接验证"
        />
        <div style={{ marginTop: 6 }}>
          <Text type="secondary" style={{ fontSize: 12 }}>
            仅展示已通过连接验证且启用的账户；未验证账户需先在账户资产页执行「验证连接」。
          </Text>
        </div>
      </div>

      <Space wrap>
        <Button
          icon={<ThunderboltOutlined />}
          loading={testing}
          disabled={!activeId}
          onClick={() => void handleTest()}
        >
          检测连接
        </Button>
        <Button icon={<ReloadOutlined />} onClick={() => void reload()}>
          刷新账户状态
        </Button>
      </Space>
      {testText && (
        <Alert
          type={testOk ? "success" : "warning"}
          showIcon
          message={testText}
        />
      )}

      <Text
        type="secondary"
        style={{ fontSize: 11, cursor: "pointer" }}
        onClick={() => navigate("/manager/ai-tools")}
      >
        数据工具权限（查库 / 调接口 / 看日志通知 / 直接执行）与 MCP 接入：
        在「AI 平台 → 助手权限」中配置 ›
      </Text>
    </div>
  );
}
