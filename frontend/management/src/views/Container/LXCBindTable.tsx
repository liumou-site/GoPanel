/** 目录绑定表格：编辑弹窗与详情抽屉共用的列定义。 */
import { Button, Empty, Space, Table, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, SaveOutlined } from "@ant-design/icons";
import type { LXCBindMount } from "@/types/container/lxc_image";
import { DetailTable } from "./detailShared";

const bindColumns: ColumnsType<LXCBindMount> = [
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
];

/** 详情抽屉中的只读目录绑定清单。 */
export function LXCBindDetailTable({
  rows,
  loading,
  onCreateGroup,
}: {
  rows: LXCBindMount[];
  loading: boolean;
  /** 从当前绑定清单生成可复用绑定组 */
  onCreateGroup?: () => void;
}) {
  return (
    <DetailTable
      title="目录绑定"
      rows={rows}
      columns={bindColumns}
      rowKey={(r) => r.source}
      empty="暂无目录绑定"
      loading={loading}
      extra={
        onCreateGroup ? (
          <Button
            size="small"
            icon={<SaveOutlined />}
            disabled={rows.length === 0 || loading}
            onClick={onCreateGroup}
          >
            生成绑定组
          </Button>
        ) : undefined
      }
    />
  );
}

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
        ...bindColumns,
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
              <Button
                danger
                type="link"
                size="small"
                icon={<DeleteOutlined />}
                disabled={submitting}
                onClick={() => onRemove(row)}
              >
                移除
              </Button>
            </Space>
          ),
        },
      ]}
    />
  );
}
