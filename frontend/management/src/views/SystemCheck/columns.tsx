/** 体检明细表列定义（按级别着色，问题项直接给出处理建议） */

import { Button, Space, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  SystemCheckItem,
  SystemCheckLevel,
} from "@/types/system/response";
import { categoryLabel } from "./grade";

/** 级别 → 标签样式与文案 */
export const levelTag: Record<
  SystemCheckLevel,
  { color: string; text: string }
> = {
  error: { color: "red", text: "必须处理" },
  warning: { color: "orange", text: "建议处理" },
  info: { color: "blue", text: "提示" },
  ok: { color: "green", text: "正常" },
};

/** 类别 → 展示名（与评分维度共用同一份，见 grade.ts） */

export const checkColumns: ColumnsType<SystemCheckItem> = [
  {
    title: "级别",
    dataIndex: "level",
    width: 92,
    render: (level: SystemCheckLevel) => (
      <Tag color={levelTag[level]?.color}>{levelTag[level]?.text ?? level}</Tag>
    ),
  },
  {
    title: "类别",
    dataIndex: "category",
    width: 110,
    render: (category: string) => categoryLabel(category),
  },
  {
    title: "体检项",
    dataIndex: "title",
    render: (title: string, record) => (
      <Space orientation="vertical" size={2}>
        <Typography.Text strong>{title}</Typography.Text>
        {record.detail ? (
          <Typography.Text type="secondary" className="check-detail">
            {record.detail}
          </Typography.Text>
        ) : null}
      </Space>
    ),
  },
  {
    title: "处理建议",
    dataIndex: "advice",
    render: (advice: string, record: SystemCheckItem) => {
      // 面板内有对应功能页时给一个直达入口。用 href 而不是 navigate：
      // 点开不会打断正在查看的体检列表。tool_call 为空则不渲染任何东西。
      const toolCall = record.tool_call;
      const link = toolCall ? (
        <Tooltip title="在面板内打开对应功能页处理">
          <Button type="link" size="small" href={toolCall}>
            去处理
          </Button>
        </Tooltip>
      ) : null;
      if (!advice) {
        // 没有建议也没有入口时沿用「无需处理」，避免整列空掉
        return (
          link ?? <Typography.Text type="secondary">无需处理</Typography.Text>
        );
      }
      return (
        <Space orientation="vertical" size={2}>
          <Typography.Text className="check-advice">{advice}</Typography.Text>
          {link}
        </Space>
      );
    },
  },
];
