/** 目录绑定列表。 */
import { Button, Empty, Popconfirm, Space, Table, Tag } from "antd";
import { DeleteOutlined } from "@ant-design/icons";
import type { LXCBindMount } from "@/types/container/lxc_image";

export function LXCBindTable({
  rows,
  loading,
  submitting,
  onToggle,
  onRemove,
}: {
  rows: LXCBindMount[];
  loading: boolean;
  submitting: boolean;
  onToggle: (row: LXCBindMount) => void;
  onRemove: (row: LXCBindMount) => void;
}) {
  return (
    <Table<LXCBindMount>
      rowKey="source"
      size="small"
      loading={loading}
      dataSource={rows}
      pagination={false}
      locale={{ emptyText: <Empty description="暂无目录绑定" /> }}
      columns={[
        {
          title: "宿主机目录",
          dataIndex: "source",
          ellipsis: true,
          render: (v: string) => <Tag>{v}</Tag>,
        },
        {
          title: "容器内路径",
          dataIndex: "target",
          width: 220,
        },
        {
          title: "模式",
          dataIndex: "readonly",
          width: 90,
          render: (v: boolean) => (
            <Tag color={v ? "orange" : "green"}>{v ? "只读" : "读写"}</Tag>
          ),
        },
        {
          title: "操作",
          width: 160,
          render: (_, row) => (
            <Space size={0}>
              <Button
                type="link"
                size="small"
                disabled={submitting}
                onClick={() => onToggle(row)}
              >
                {row.readonly ? "设为读写" : "设为只读"}
              </Button>
              <Popconfirm
                title="移除这条目录绑定？"
                description="只删除容器配置，不会删除宿主机目录。"
                okText="移除"
                cancelText="取消"
                onConfirm={() => onRemove(row)}
              >
                <Button
                  danger
                  type="link"
                  size="small"
                  icon={<DeleteOutlined />}
                  disabled={submitting}
                >
                  移除
                </Button>
              </Popconfirm>
            </Space>
          ),
        },
      ]}
    />
  );
}
