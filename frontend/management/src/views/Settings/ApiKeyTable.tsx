/** API Key 列表（自 ApiKeyTab 拆分，保持页面组件行数可控）。 */
import { Button, Input, Popconfirm, Space, Table, Tag } from "antd";
import {
  CopyOutlined,
  DeleteOutlined,
  EditOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import type { ApiKeyItem } from "@/types/manager/settings/apikey";
import { formatDate } from "@/utils/format";

interface Props {
  keys: ApiKeyItem[];
  loading: boolean;
  onEdit: (item: ApiKeyItem) => void;
  onRemove: (item: ApiKeyItem) => void;
  onRotate: (item: ApiKeyItem) => void;
  onCopy: (value: string) => void;
}

/** 权限摘要：资源:动作，空权限显示未配置。 */
function permissionText(item: ApiKeyItem): string {
  const list = item.permissions || [];
  if (list.length === 0) {
    return "未配置（拒绝调用）";
  }
  return list
    .map(
      (permission) => `${permission.resource}:${permission.actions.join(",")}`,
    )
    .join("; ");
}

export default function ApiKeyTable({
  keys,
  loading,
  onEdit,
  onRemove,
  onRotate,
  onCopy,
}: Props) {
  const columns = [
    { title: "名称", dataIndex: "name", width: 140 },
    {
      title: "密钥",
      dataIndex: "key_mask",
      width: 240,
      render: (_: unknown, record: ApiKeyItem) => (
        <Space.Compact style={{ width: "100%" }}>
          <Input
            readOnly
            value={record.key_mask || record.key || "仅创建时显示"}
            style={{ fontFamily: "monospace" }}
          />
          {record.key ? (
            <Button
              icon={<CopyOutlined />}
              onClick={() => onCopy(record.key!)}
            />
          ) : null}
        </Space.Compact>
      ),
    },
    {
      title: "业务权限",
      dataIndex: "permissions",
      width: 260,
      render: (_: unknown, record: ApiKeyItem) => (
        <Tag color={(record.permissions || []).length > 0 ? "blue" : "red"}>
          {permissionText(record)}
        </Tag>
      ),
    },
    {
      title: "IP 白名单",
      dataIndex: "whitelist",
      render: (list: string[]) =>
        (list || []).map((item) => <Tag key={item}>{item}</Tag>),
    },
    {
      title: "状态",
      dataIndex: "enabled",
      width: 80,
      render: (on: boolean) =>
        on ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>,
    },
    {
      title: "过期时间",
      dataIndex: "expires_at",
      width: 130,
      render: (v?: number) => (v ? formatDate(v) : "永不过期"),
    },
    {
      title: "创建时间",
      dataIndex: "created_at",
      width: 120,
      render: (v: number) => formatDate(v),
    },
    {
      title: "操作",
      key: "action",
      width: 230,
      render: (_: unknown, record: ApiKeyItem) => (
        <Space>
          <Button
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="轮换后旧密钥立即失效，确认轮换？"
            onConfirm={() => onRotate(record)}
          >
            <Button size="small" icon={<ReloadOutlined />}>
              轮换
            </Button>
          </Popconfirm>
          <Popconfirm
            title="删除后使用该 Key 的调用将立即失效，确认删除？"
            onConfirm={() => onRemove(record)}
          >
            <Button size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  return (
    <Table
      rowKey="id"
      size="small"
      columns={columns}
      dataSource={keys}
      loading={loading}
      pagination={false}
      scroll={{ x: 1100 }}
      locale={{ emptyText: "暂无 API Key" }}
    />
  );
}
