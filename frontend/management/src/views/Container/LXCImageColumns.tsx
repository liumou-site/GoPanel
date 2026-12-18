/** LXC 镜像列表列定义（从镜像页拆出，控制单文件行数）。 */
import { Button, Popconfirm, Space, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import { PlusOutlined } from "@ant-design/icons";
import type { LXCImageEntry } from "@/types/container/lxc_image";

const formatSize = (bytes: number) => {
  if (!bytes) return "-";
  if (bytes >= 1 << 30) return `${(bytes / (1 << 30)).toFixed(2)} GiB`;
  if (bytes >= 1 << 20) return `${(bytes / (1 << 20)).toFixed(1)} MiB`;
  if (bytes >= 1024) return `${(bytes / 1024).toFixed(0)} KiB`;
  return `${bytes} B`;
};

const formatTime = (seconds: number) =>
  seconds ? new Date(seconds * 1000).toLocaleString("zh-CN") : "-";

/** 构建 LXC 镜像表格列：绝对路径列自适应剩余宽度，其余字段紧凑单行展示。 */
export function lxcImageColumns(opts: {
  allowCreate: boolean;
  onCreate: (row: LXCImageEntry) => void;
  onRemove: (row: LXCImageEntry) => void;
}): ColumnsType<LXCImageEntry> {
  const { allowCreate, onCreate, onRemove } = opts;
  return [
    {
      title: "镜像",
      dataIndex: "id",
      width: 220,
      ellipsis: true,
      render: (_, row) => {
        const text = row.name.replace(/^lxc\//, "") || row.id;
        return (
          <Typography.Text ellipsis={{ tooltip: text }}>{text}</Typography.Text>
        );
      },
    },
    {
      title: "架构",
      dataIndex: "arch",
      width: 140,
      render: (_: string, row) =>
        row.arch && row.arch !== "rootfs" ? (
          <span className="lxc-image-nowrap">
            {row.arch}
            {row.variant && row.variant !== "default"
              ? ` (${row.variant})`
              : ""}
          </span>
        ) : (
          <span className="text-secondary">-</span>
        ),
    },
    {
      title: "绝对路径",
      dataIndex: "path",
      ellipsis: true,
      render: (path: string, row) =>
        path ? (
          <Typography.Text
            copyable={{ text: path }}
            ellipsis={{ tooltip: path }}
            style={{ fontSize: 12 }}
          >
            {path}
          </Typography.Text>
        ) : (
          <span className="text-secondary">{row.file || "-"}</span>
        ),
    },
    {
      title: "大小",
      dataIndex: "size",
      width: 100,
      render: (size: number) => (
        <span className="lxc-image-nowrap">{formatSize(size)}</span>
      ),
    },
    {
      title: "创建时间",
      dataIndex: "created",
      width: 180,
      render: (created: number) => (
        <span className="lxc-image-nowrap">{formatTime(created)}</span>
      ),
    },
    {
      title: "操作",
      width: 180,
      render: (_, row) => (
        <Space>
          <Tooltip
            title={allowCreate ? "" : "切换当前引擎为 LXC 后才能从镜像创建容器"}
          >
            <Button
              type="link"
              size="small"
              icon={<PlusOutlined />}
              disabled={!allowCreate}
              onClick={() => onCreate(row)}
            >
              创建容器
            </Button>
          </Tooltip>
          <Popconfirm
            title={`删除镜像 ${row.name}？`}
            description="仅删除镜像缓存 / 本地模板文件，不会删除已有容器；PVE 模板缓存中的文件会直接从宿主机删除。"
            onConfirm={() => onRemove(row)}
          >
            <Button type="link" size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
