/** 绑定组列表：检索结果、分页与行操作。 */
import {
  Alert,
  Button,
  Empty,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
} from "antd";
import { DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { LXCBindGroup } from "@/types/container/lxc_bind_group";
import type { LXCBindMount } from "@/types/container/lxc_image";

export function LXCBindGroupTable({
  groups,
  loading,
  query,
  page,
  pageSize,
  onPageChange,
  onEdit,
  onRemove,
}: {
  groups: LXCBindGroup[];
  loading: boolean;
  query: string;
  page: number;
  pageSize: number;
  onPageChange: (page: number, pageSize: number) => void;
  onEdit: (row: LXCBindGroup) => void;
  onRemove: (row: LXCBindGroup) => void;
}) {
  return (
    <>
      {groups.length === 0 && !loading ? (
        <Empty
          description={
            query.trim()
              ? "没有匹配的绑定组"
              : "暂无绑定组，新建后可被不同容器复用"
          }
        />
      ) : (
        <Table<LXCBindGroup>
          rowKey="id"
          size="small"
          loading={loading}
          dataSource={groups}
          pagination={{
            current: page,
            pageSize,
            total: groups.length,
            showSizeChanger: true,
            pageSizeOptions: [10, 20, 50],
            showTotal: (total) => `共 ${total} 个绑定组`,
            onChange: onPageChange,
          }}
          columns={[
            {
              title: "名称",
              dataIndex: "name",
              render: (value: string) => (
                <Typography.Text strong>{value}</Typography.Text>
              ),
            },
            {
              title: "描述",
              dataIndex: "description",
              ellipsis: true,
              render: (value?: string) =>
                value || <Typography.Text type="secondary">—</Typography.Text>,
            },
            {
              title: "条目",
              dataIndex: "binds",
              width: 90,
              render: (binds: LXCBindMount[]) => (
                <Tag
                  color={
                    binds.some((bind) => bind.readonly) ? "orange" : "green"
                  }
                >
                  {binds.length} 条
                </Tag>
              ),
            },
            {
              title: "更新时间",
              dataIndex: "updated_at",
              width: 170,
              render: (value: string) => new Date(value).toLocaleString(),
            },
            {
              title: "操作",
              width: 130,
              render: (_, row) => (
                <Space size={0}>
                  <Button
                    type="link"
                    size="small"
                    icon={<EditOutlined />}
                    onClick={() => onEdit(row)}
                  >
                    编辑
                  </Button>
                  <Popconfirm
                    title="删除这个绑定组？"
                    description="只删除组配置，不影响已应用该组的容器。"
                    okText="删除"
                    cancelText="取消"
                    onConfirm={() => onRemove(row)}
                  >
                    <Button
                      danger
                      type="link"
                      size="small"
                      icon={<DeleteOutlined />}
                    >
                      删除
                    </Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      )}
      <Alert
        style={{ marginTop: 12 }}
        type="info"
        showIcon
        message="绑定组是独立模板，应用到容器时会复制配置，不会与容器保持运行时引用。"
      />
    </>
  );
}
