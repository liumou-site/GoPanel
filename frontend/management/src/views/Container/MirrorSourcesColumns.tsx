/** 镜像加速源表格列定义与可选源判定（自 MirrorSourcesCard 拆分） */
import { Button, Space, Tag, Typography } from "antd";
import { ThunderboltOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type { DockerMirrorSource } from "@/types/container/response";
import { equalsCI } from "@/utils/strEq";

/** 可选源：上游允许选用且最近检测在线（login 源需要登录态，不提供一键应用） */
export const usableMirrorSource = (row: DockerMirrorSource) =>
  row.selectable &&
  equalsCI(row.status, "online") &&
  !equalsCI(row.access, "login");

export default function buildMirrorColumns(
  applyPanel: (url: string) => void,
): ColumnsType<DockerMirrorSource> {
  return [
    {
      title: "名称",
      dataIndex: "name",
      render: (_, row) => (
        <Space size={4}>
          <span>{row.name}</span>
          {row.official && <Tag color="blue">官方</Tag>}
        </Space>
      ),
    },
    {
      title: "地址",
      dataIndex: "url",
      render: (v: string) => <Typography.Text copyable>{v}</Typography.Text>,
    },
    {
      title: "标签",
      dataIndex: "tags",
      render: (tags: DockerMirrorSource["tags"]) => (
        <Space size={4} wrap>
          {tags.map((t) => (
            <Tag key={t.name} color={t.color || undefined}>
              {t.name}
            </Tag>
          ))}
        </Space>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      render: (v: string, row) => (
        <Space size={4}>
          <Tag color={v === "online" ? "green" : "red"}>
            {v === "online" ? "在线" : "离线"}
          </Tag>
          {equalsCI(row.access, "login") && <Tag color="orange">需登录</Tag>}
          {row.access === "private" && <Tag>内网</Tag>}
        </Space>
      ),
    },
    {
      title: "操作",
      key: "action",
      render: (_, row) => (
        <Button
          size="small"
          type="link"
          icon={<ThunderboltOutlined />}
          disabled={!usableMirrorSource(row)}
          onClick={() => applyPanel(row.url)}
        >
          面板加速
        </Button>
      ),
    },
  ];
}
