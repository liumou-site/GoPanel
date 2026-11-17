/**
 * 多节点体检总览表：本机与全部在线受管节点横向比健康度
 *
 * 只有一台机器（单机部署）时整块不渲染——一行表格对自己没有比较价值，
 * 页面上方本来就有本机摘要卡。
 *
 * 采集失败的节点不会消失：它们排在最后并给出原因（离线 / 不可达）。
 * 一台不通的机器从列表里默默消失，比报错更危险。
 */

import { Card, Space, Table, Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  SystemCheckNodeSummary,
  SystemCheckNodeResult,
} from "@/types/system/response";
import { gradeOf } from "./grade";

interface CheckNodesPanelProps {
  summary: SystemCheckNodeSummary | null;
  loading: boolean;
}

/** 逐节点体检明细列（体检页总览表与首页体检弹窗共用，避免两处口径走样） */
export const nodeColumns: ColumnsType<SystemCheckNodeResult> = [
  {
    title: "节点",
    dataIndex: "name",
    render: (name: string, record) => (
      <Space size={4}>
        <Typography.Text strong>{name}</Typography.Text>
        {record.kind === "local" ? <Tag color="blue">本机</Tag> : null}
      </Space>
    ),
  },
  {
    title: "分值",
    dataIndex: "score",
    width: 88,
    render: (_: unknown, record) =>
      record.status && record.report?.score?.available
        ? `${record.report.score.score} 分`
        : "—",
  },
  {
    title: "等级",
    width: 84,
    render: (_: unknown, record) => {
      if (!record.status) return <Tag>采集失败</Tag>;
      const meta = gradeOf(record.report?.score?.grade);
      return <Tag color={meta.tagColor}>{meta.text}</Tag>;
    },
  },
  {
    title: "问题分布",
    render: (_: unknown, record) => {
      if (!record.status || !record.report) {
        return (
          <Tooltip title={record.message || "节点不可达"}>
            <Typography.Text type="secondary">
              {record.message || "节点不可达"}
            </Typography.Text>
          </Tooltip>
        );
      }
      const { error, warning, info } = record.report;
      return (
        <Space size={4} wrap>
          <Tag color="red">必须处理 {error}</Tag>
          <Tag color="orange">建议处理 {warning}</Tag>
          <Tag color="blue">提示 {info}</Tag>
        </Space>
      );
    },
  },
  {
    title: "主机名",
    width: 160,
    render: (_: unknown, record) => record.report?.hostname || "—",
  },
];

export default function CheckNodesPanel({
  summary,
  loading,
}: CheckNodesPanelProps) {
  if (!summary) return null;
  // 单机部署（只有本机一行）不展示：横向比较在只有一行时没有信息量
  if (summary.total <= 1 && summary.failed === 0) return null;

  const meta = gradeOf(summary.grade);
  return (
    <Card
      size="small"
      loading={loading && !summary}
      title="多节点体检总览"
      extra={
        <Space size={8} wrap>
          <Tag color={meta.tagColor}>总览 {meta.text}</Tag>
          <Typography.Text type="secondary">
            平均 {summary.available ? `${summary.avg_score} 分` : "—"}
          </Typography.Text>
          {summary.available ? (
            <Typography.Text type="secondary">
              最低 {summary.min_node} {summary.min_score} 分
            </Typography.Text>
          ) : null}
          {summary.failed > 0 ? (
            <Typography.Text type="danger">
              {summary.failed} 台采集失败
            </Typography.Text>
          ) : null}
        </Space>
      }
    >
      <Typography.Paragraph type="secondary" style={{ fontSize: 12 }}>
        等级取最低分节点（木桶口径）：一台机器开不了机，不该被其余机器的满分抬成「优秀」；
        平均分不含采集失败的节点。
      </Typography.Paragraph>
      <Table
        rowKey={(record) => record.uuid || "local"}
        size="small"
        columns={nodeColumns}
        dataSource={summary.items}
        pagination={false}
        scroll={{ x: 640 }}
      />
    </Card>
  );
}
