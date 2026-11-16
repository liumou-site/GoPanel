/** AI 平台账户列表列定义：账户、连接状态、余额、最近检测与操作菜单 */
import { Button, Dropdown, Space, Tag, Tooltip } from "antd";
import type { TableColumnsType } from "antd";
import {
  ApiOutlined,
  CheckCircleOutlined,
  DeleteOutlined,
  EditOutlined,
  ThunderboltOutlined,
  WalletOutlined,
} from "@ant-design/icons";
import type { AiAccount, AiAccountStatus } from "@/types/aiAsset";

/** 操作菜单项标识，由页面映射为具体接口调用 */
export type AccountActionKey =
  "verify" | "health" | "quota" | "bind" | "delete";

const STATUS_META: Record<string, { text: string; color: string }> = {
  ok: { text: "正常", color: "green" },
  slow: { text: "较慢", color: "orange" },
  failed: { text: "失败", color: "red" },
  unknown: { text: "未检测", color: "default" },
};

const timeText = (value: number) =>
  value
    ? new Date(value * 1000).toLocaleString("zh-CN", { hour12: false })
    : "-";

const quotaText = (status?: AiAccountStatus) => {
  if (!status?.has_quota) return <span className="ai-asset-muted">-</span>;
  const unit = status.currency ? ` ${status.currency}` : "";
  return `${status.total_available.toFixed(2)}${unit}`;
};

/** 最近一次巡检时间（无数据回退为 0） */
export const lastCheckedAt = (rows: AiAccount[]) =>
  Math.max(0, ...rows.map((row) => row.status?.checked_at || 0));

/** 汇总卡片用统计口径：正常 / 异常 / 可用余额合计 */
export const summarizeAccounts = (rows: AiAccount[]) => ({
  ok: rows.filter((row) => row.status?.health_status === "ok").length,
  failed: rows.filter((row) => row.status?.health_status === "failed").length,
  quota: rows.reduce(
    (sum, row) =>
      sum + (row.status?.has_quota ? row.status.total_available : 0),
    0,
  ),
});

interface ColumnOptions {
  busy: string;
  onEdit: (row: AiAccount) => void;
  onAction: (row: AiAccount, key: AccountActionKey) => void;
}

export function buildAccountColumns({
  busy,
  onEdit,
  onAction,
}: ColumnOptions): TableColumnsType<AiAccount> {
  return [
    {
      title: "账户",
      dataIndex: "name",
      render: (_: unknown, row) => (
        <Space orientation="vertical" size={0}>
          <Space size={6}>
            <strong>{row.name}</strong>
            {row.verified ? (
              <Tag color="green">已验证</Tag>
            ) : (
              <Tag color="orange">待验证</Tag>
            )}
            {row.enabled === "off" && <Tag>停用</Tag>}
          </Space>
          <span className="ai-asset-muted">
            {row.platform_name} · {row.key_mask || "未设置密钥"}
          </span>
        </Space>
      ),
    },
    { title: "模型", dataIndex: "model", render: (v: string) => v || "-" },
    {
      title: "连接状态",
      key: "health",
      render: (_: unknown, row) => {
        const status = row.status;
        const meta =
          STATUS_META[status?.health_status || "unknown"] ||
          STATUS_META.unknown;
        return (
          <Space orientation="vertical" size={0}>
            <span
              className={`ai-asset-status ai-asset-status-${status?.health_status || "unknown"}`}
            >
              <span className="ai-asset-status-dot" />
              <Tag color={meta.color} style={{ marginInlineEnd: 0 }}>
                {meta.text}
              </Tag>
              {status?.response_ms ? (
                <span className="ai-asset-muted">{status.response_ms}ms</span>
              ) : null}
            </span>
            {status?.message && (
              <Tooltip title={status.message}>
                <span className="ai-asset-muted">
                  {status.message.slice(0, 22)}
                </span>
              </Tooltip>
            )}
          </Space>
        );
      },
    },
    {
      title: "余额",
      key: "quota",
      render: (_: unknown, row) => (
        <Space orientation="vertical" size={0}>
          <strong>{quotaText(row.status)}</strong>
          <span className="ai-asset-muted">
            {row.status?.has_quota && row.status
              ? `总额 ${row.status.total_granted.toFixed(2)}`
              : row.status?.quota_message || "未查询"}
          </span>
        </Space>
      ),
    },
    {
      title: "最近检测",
      key: "checked",
      render: (_: unknown, row) => (
        <span className="ai-asset-muted">
          {timeText(row.status?.checked_at || 0)}
        </span>
      ),
    },
    {
      title: "操作",
      key: "actions",
      width: 230,
      render: (_: unknown, row) => (
        <Space size={2}>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(row)}
          >
            编辑
          </Button>
          <Dropdown
            menu={{
              items: [
                {
                  key: "verify",
                  label: "验证连接",
                  icon: <CheckCircleOutlined />,
                },
                { key: "health", label: "检测连接", icon: <ApiOutlined /> },
                { key: "quota", label: "查询余额", icon: <WalletOutlined /> },
                {
                  key: "bind",
                  label: "设为助手使用",
                  icon: <ThunderboltOutlined />,
                },
                {
                  key: "delete",
                  label: "删除账户",
                  danger: true,
                  icon: <DeleteOutlined />,
                },
              ],
              onClick: ({ key }) => onAction(row, key as AccountActionKey),
            }}
          >
            <Button type="link" size="small" loading={busy === row.uuid}>
              更多
            </Button>
          </Dropdown>
        </Space>
      ),
    },
  ];
}

export { timeText };
