/** 导入结果：警告提示 + 汇总 + 逐条结果表 */

import { Alert, Table, Tag, Typography } from "antd";
import type {
  BastionImportItem,
  BastionImportResult,
} from "@/types/bastion/response";
import "./bastion.css";

/** 逐条处理结果展示映射 */
const ACTION_MAP: Record<string, { color: string; text: string }> = {
  created: { color: "green", text: "新增" },
  updated: { color: "blue", text: "更新" },
  skipped: { color: "default", text: "跳过" },
  failed: { color: "red", text: "失败" },
};

export default function ImportResult({
  result,
}: {
  result: BastionImportResult;
}) {
  return (
    <>
      {result.warnings.map((w) => (
        <Alert key={w} type="warning" showIcon message={w} />
      ))}
      <Typography.Paragraph className="bastion-import-summary">
        共解析 {result.total} 台：新增
        <Tag color="green">{result.created}</Tag>
        更新
        <Tag color="blue">{result.updated}</Tag>
        跳过
        <Tag>{result.skipped}</Tag>
        失败
        <Tag color="red">{result.failed}</Tag>
      </Typography.Paragraph>
      <Table<BastionImportItem>
        rowKey={(r) => `${r.line}-${r.name}-${r.host}`}
        size="small"
        pagination={false}
        scroll={{ y: 240 }}
        dataSource={result.items}
        columns={[
          { title: "主机", dataIndex: "name", key: "name" },
          {
            title: "地址",
            key: "host",
            render: (_, r) => `${r.host}:${r.port}`,
          },
          {
            title: "结果",
            dataIndex: "action",
            key: "action",
            render: (v: string) => {
              const s = ACTION_MAP[v] || ACTION_MAP.skipped;
              return <Tag color={s.color}>{s.text}</Tag>;
            },
          },
          { title: "说明", dataIndex: "message", key: "message" },
        ]}
      />
    </>
  );
}
