/** 体检明细表列定义（按级别着色，问题项直接给出处理建议） */

import { Space, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  SystemCheckItem,
  SystemCheckLevel,
} from "@/types/system/response";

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

/** 类别 → 展示名 */
export const categoryText: Record<string, string> = {
  firewall: "防火墙",
  fstab: "挂载持久化",
  disk: "磁盘容量",
  inode: "inode",
  boot: "ESP / 引导",
};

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
    render: (category: string) => categoryText[category] ?? category,
  },
  {
    title: "体检项",
    dataIndex: "title",
    render: (title: string, record) => (
      <Space direction="vertical" size={2}>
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
    render: (advice: string) =>
      advice ? (
        <Typography.Text className="check-advice">{advice}</Typography.Text>
      ) : (
        <Typography.Text type="secondary">无需处理</Typography.Text>
      ),
  },
];
