/**
 * 系统设置 — 配置包预览面板
 *
 * 展示逐项差异（包内值 / 本机当前值 / 状态 / 说明），只有「可导入」的项能勾选；
 * 同时回显配置包的来源信息与「不包含什么」，避免用户以为导全了。
 */
import { Alert, Table, Tag, Typography } from "antd";
import type {
  TransferItem,
  TransferPlan,
} from "@/types/manager/settings/transfer";

const ACTION_TAG: Record<string, { color: string; text: string }> = {
  update: { color: "blue", text: "可导入" },
  same: { color: "default", text: "与本机一致" },
  skip: { color: "warning", text: "跳过" },
};

const COLUMNS = [
  { title: "配置项", dataIndex: "label", width: 140 },
  { title: "包内值", dataIndex: "incoming" },
  { title: "本机当前值", dataIndex: "current" },
  {
    title: "状态",
    dataIndex: "action",
    width: 120,
    render: (action: string) => {
      const tag = ACTION_TAG[action] ?? { color: "default", text: action };
      return <Tag color={tag.color}>{tag.text}</Tag>;
    },
  },
  {
    title: "说明",
    dataIndex: "reason",
    render: (reason?: string) => reason || "—",
  },
];

interface Props {
  /** 预览结果 */
  plan: TransferPlan;
  /** 已勾选的配置项键 */
  selected: string[];
  /** 勾选变化回调 */
  onSelect: (keys: string[]) => void;
}

export default function TransferPreviewPanel({
  plan,
  selected,
  onSelect,
}: Props) {
  return (
    <>
      <Typography.Text type="secondary">
        配置包来自面板 {plan.panel_version || "unknown"}（导出于{" "}
        {new Date(plan.exported_at * 1000).toLocaleString()}，数据库{" "}
        {plan.source?.db_type || "unknown"}）
      </Typography.Text>
      {plan.warnings.length > 0 && (
        <Alert
          type="warning"
          showIcon
          message="提示"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {plan.warnings.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          }
        />
      )}
      <Table<TransferItem>
        size="small"
        rowKey="key"
        pagination={false}
        dataSource={plan.items}
        columns={COLUMNS}
        rowSelection={{
          selectedRowKeys: selected,
          onChange: (keys) => onSelect(keys as string[]),
          getCheckboxProps: (record) => ({
            disabled: record.action !== "update",
          }),
        }}
      />
      {plan.excluded.length > 0 && (
        <Alert
          type="info"
          showIcon
          message="配置包内不含以下内容"
          description={
            <ul style={{ margin: 0, paddingLeft: 18 }}>
              {plan.excluded.map((item) => (
                <li key={item}>{item}</li>
              ))}
            </ul>
          }
        />
      )}
    </>
  );
}
