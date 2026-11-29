/** 镜像加速源表格列定义与可选源判定（自 MirrorSourcesCard 拆分） */
import { Button, Space, Tag, Typography } from "antd";
import { MinusCircleOutlined, PlusCircleOutlined } from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type { DockerMirrorSource } from "@/types/container/response";
import { equalsCI } from "@/utils/strEq";

/** 面板加速镜像池上限（与后端 MaxImageMirrorPool 保持一致） */
export const MAX_MIRROR_POOL = 3;

/** 可选源：上游允许选用且最近检测在线（login 源需要登录态，不提供一键应用） */
export const usableMirrorSource = (row: DockerMirrorSource) =>
  row.selectable &&
  equalsCI(row.status, "online") &&
  !equalsCI(row.access, "login");

/** 加速源 URL → 镜像池里的「主机[:端口]」（后端保存时同样只保留主机）。 */
export function mirrorPoolHost(raw: string): string {
  const text = (raw || "").trim();
  if (!text) return "";
  try {
    return new URL(text).host.toLowerCase();
  } catch {
    return text
      .replace(/^https?:\/\//i, "")
      .replace(/\/.*$/, "")
      .toLowerCase();
  }
}

/** 镜像池站点的客户端校验：只接受「主机[:端口]」，避免把带路径/空格的串提交到后端。 */
export function isMirrorPoolHost(host: string): boolean {
  return /^[a-z0-9.-]+(:\d{1,5})?$/i.test(host);
}

export default function buildMirrorColumns({
  pool,
  saving = false,
  onAdd,
  onRemove,
}: {
  /** 当前镜像池（主机[:端口]） */
  pool: string[];
  /** 镜像池保存中：禁用按钮，避免连点 */
  saving?: boolean;
  onAdd: (url: string) => void;
  onRemove: (host: string) => void;
}): ColumnsType<DockerMirrorSource> {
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
      title: "面板镜像池",
      key: "pool",
      render: (_, row) => {
        const host = mirrorPoolHost(row.url);
        // 已在池内的站点始终允许移出（即使当前离线 / 需登录，否则清不掉）
        if (pool.includes(host)) {
          return (
            <Button
              size="small"
              type="link"
              danger
              icon={<MinusCircleOutlined />}
              disabled={saving}
              onClick={() => onRemove(host)}
            >
              移出池子
            </Button>
          );
        }
        if (!usableMirrorSource(row)) {
          return <Tag>不可用</Tag>;
        }
        return (
          <Button
            size="small"
            type="link"
            icon={<PlusCircleOutlined />}
            disabled={saving || pool.length >= MAX_MIRROR_POOL}
            onClick={() => onAdd(row.url)}
          >
            加入池子
          </Button>
        );
      },
    },
  ];
}
