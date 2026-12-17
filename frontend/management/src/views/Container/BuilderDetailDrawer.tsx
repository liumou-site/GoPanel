/** 构建器详情抽屉：实例信息与节点列表 */
import { Descriptions, Drawer, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type {
  DockerBuilder,
  DockerBuilderNode,
} from "@/types/container/builder";
import { BuilderStatusTag } from "./builderMeta";
import { DetailTable, detailTime } from "./detailShared";
import { formatBytes } from "@/utils/format";

const { Text } = Typography;

function nodeExtra(n: DockerBuilderNode): string {
  const items: string[] = [];
  for (const flag of n.flags ?? []) items.push(flag);
  for (const [k, v] of Object.entries(n.driver_opts ?? {}))
    items.push(`${k}=${v}`);
  for (const [k, v] of Object.entries(n.labels ?? {})) items.push(`${k}=${v}`);
  return items.join("；");
}

function nodeColumns(): ColumnsType<DockerBuilderNode> {
  return [
    { title: "节点", dataIndex: "name", width: 140, ellipsis: true },
    {
      title: "端点",
      dataIndex: "endpoint",
      ellipsis: true,
      render: (v: string) => (v ? <Text copyable>{v}</Text> : "-"),
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 100,
      render: (v: string) => <BuilderStatusTag status={v} />,
    },
    {
      title: "BuildKit",
      dataIndex: "buildkit_version",
      width: 140,
      render: (v?: string) => v || "-",
    },
    {
      title: "平台",
      dataIndex: "platforms",
      width: 220,
      render: (v?: string[]) =>
        v && v.length > 0 ? (
          <span>
            {v.map((p) => (
              <Tag key={p} style={{ marginBottom: 4 }}>
                {p}
              </Tag>
            ))}
          </span>
        ) : (
          "-"
        ),
    },
    {
      title: "附加配置",
      key: "extra",
      ellipsis: true,
      render: (_: unknown, n: DockerBuilderNode) => nodeExtra(n) || "-",
    },
  ];
}

interface Props {
  open: boolean;
  detail: DockerBuilder | null;
  onClose: () => void;
}

export default function BuilderDetailDrawer({ open, detail, onClose }: Props) {
  return (
    <Drawer
      title={detail ? `构建器详情 ${detail.name}` : "构建器详情"}
      open={open}
      size={900}
      onClose={onClose}
    >
      {detail && (
        <>
          <Descriptions column={2} size="small" bordered>
            <Descriptions.Item label="名称" span={2}>
              <Text copyable>{detail.name}</Text>
              {detail.current ? (
                <Tag color="green" style={{ marginLeft: 8 }}>
                  当前
                </Tag>
              ) : null}
            </Descriptions.Item>
            <Descriptions.Item label="驱动">
              {detail.driver || "-"}
            </Descriptions.Item>
            <Descriptions.Item label="状态">
              <BuilderStatusTag status={detail.status} />
            </Descriptions.Item>
            <Descriptions.Item label="节点数">
              {detail.node_count}
            </Descriptions.Item>
            <Descriptions.Item label="缓存大小">
              {detail.cache_bytes === undefined
                ? "-"
                : formatBytes(detail.cache_bytes)}
            </Descriptions.Item>
            <Descriptions.Item label="动态构建器">
              {detail.dynamic ? "是" : "否"}
            </Descriptions.Item>
            <Descriptions.Item label="最近活动" span={2}>
              {detailTime(detail.last_activity)}
            </Descriptions.Item>
          </Descriptions>
          <DetailTable
            title="节点列表"
            rows={detail.nodes ?? []}
            columns={nodeColumns()}
            rowKey={(r) => r.name}
            empty="暂无节点"
          />
        </>
      )}
    </Drawer>
  );
}
