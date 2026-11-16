/** 仓库源列表列定义 */

import { Button, Space, Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, EditOutlined, SyncOutlined } from "@ant-design/icons";
import type { StoreRepoItem } from "@/types/store/response";
import { formatDateTime } from "@/utils/format";

interface RepoColumnsOptions {
  syncing: boolean; /** 是否正在同步（用于 loading 状态） */
  onSync: (record: StoreRepoItem) => void; /** 同步仓库回调 */
  onEdit: (record: StoreRepoItem) => void; /** 编辑仓库回调 */
  onDelete: (record: StoreRepoItem) => void; /** 删除仓库回调 */
}

export function RepoColumns({
  syncing,
  onSync,
  onEdit,
  onDelete,
}: RepoColumnsOptions): ColumnsType<StoreRepoItem> {
  return [
    {
      title: "仓库名称",
      dataIndex: "name",
      render: (_, record) => (
        <Space>
          <span>{record.name}</span>
          {record.official === "1" ? <Tag color="gold">中心商店</Tag> : null}
          {record.enabled === "1" ? null : <Tag>已停用</Tag>}
        </Space>
      ),
    },
    {
      title: "唯一 KEY",
      dataIndex: "key",
      width: 170,
      ellipsis: true,
      render: (value: string) => (
        <Typography.Text code copyable={value ? { text: value } : undefined}>
          {value || "-"}
        </Typography.Text>
      ),
    },
    {
      title: "仓库地址",
      dataIndex: "url",
      ellipsis: true,
      render: (value: string) => (
        <Typography.Text copyable={{ text: value }}>{value}</Typography.Text>
      ),
    },
    {
      title: "应用数量",
      dataIndex: "app_count",
      width: 90,
      render: (value: number) => value ?? 0,
    },
    {
      title: "最近同步",
      dataIndex: "last_sync_at",
      width: 190,
      render: (value: number, record) => (
        <Space orientation="vertical" size={0}>
          <span>{value ? formatDateTime(value) : "尚未同步"}</span>
          {record.last_sync_error ? (
            <Typography.Text type="danger" ellipsis style={{ maxWidth: 240 }}>
              {record.last_sync_error}
            </Typography.Text>
          ) : null}
        </Space>
      ),
    },
    {
      title: "操作",
      key: "action",
      width: 220,
      render: (_, record) => (
        <Space size="small">
          <Button
            type="link"
            size="small"
            icon={<SyncOutlined />}
            loading={syncing}
            onClick={() => onSync(record)}
          >
            同步
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          <Button
            type="link"
            size="small"
            danger
            icon={<DeleteOutlined />}
            onClick={() => onDelete(record)}
          >
            删除
          </Button>
        </Space>
      ),
    },
  ];
}
