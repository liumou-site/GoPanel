/**
 * Docker 配置的「配置值 / 实际生效值」对照表。
 *
 * 为什么不是一串状态标签：标签只能回答「生效了没」，回答不了「现在到底
 * 在用什么」。用户改完配置最想知道的是这两个值差在哪，所以这里把每一项
 * 的配置值与实际生效值并排成两列，一眼能看出「我写的是 10m，实际是 100m」。
 *
 * 差异项排在前面：需要动作的行不该淹没在十几行「已生效」里。
 */
import { Table, Tag, Tooltip, Typography } from "antd";
import type { DockerDaemonItemStatus } from "@/types/container/response";

/** 状态列：待重启给提示色，未知给中性色，已生效给成功色 */
const STATUS_TAG: Record<string, { text: string; color?: string }> = {
  active: { text: "已生效", color: "success" },
  pending_restart: { text: "待重启", color: "warning" },
  unknown: { text: "状态未知" },
};

export default function DaemonStatusTable({
  items,
  note,
}: {
  items: DockerDaemonItemStatus[];
  note?: string;
}) {
  const rows = [...items].sort((a, b) => weight(a.status) - weight(b.status));

  return (
    <Table<DockerDaemonItemStatus>
      size="small"
      rowKey="key"
      pagination={false}
      dataSource={rows}
      locale={{ emptyText: "暂无配置项状态" }}
      caption={
        note ? (
          <Typography.Text type="secondary">{note}</Typography.Text>
        ) : undefined
      }
      columns={[
        {
          title: "配置项",
          dataIndex: "label",
          width: 150,
          render: (_: unknown, row: DockerDaemonItemStatus) =>
            row.label || row.key,
        },
        {
          title: "当前配置值",
          dataIndex: "configured",
          render: (v?: string) => (
            <Typography.Text code>{v || "—"}</Typography.Text>
          ),
        },
        {
          title: "当前生效值",
          dataIndex: "runtime",
          render: (v: string | undefined, row: DockerDaemonItemStatus) =>
            row.status === "unknown" || !v ? (
              <Typography.Text type="secondary">未知</Typography.Text>
            ) : (
              <Typography.Text code>{v}</Typography.Text>
            ),
        },
        {
          title: "状态",
          dataIndex: "status",
          width: 100,
          render: (status: string, row) => {
            const view = STATUS_TAG[status] ?? STATUS_TAG.unknown;
            return (
              <Tooltip title={row.note}>
                <Tag color={view.color}>{view.text}</Tag>
              </Tooltip>
            );
          },
        },
      ]}
    />
  );
}

/** 排序权重：待重启（要动作）> 未知 > 已生效 */
function weight(status: string): number {
  if (status === "pending_restart") return 0;
  if (status === "unknown") return 1;
  return 2;
}
