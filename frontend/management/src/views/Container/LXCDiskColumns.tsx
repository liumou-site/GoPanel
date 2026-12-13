/** LXC 附加磁盘表格列定义（从磁盘管理弹窗拆出，控制单文件行数）。 */
import { Button, Popconfirm, Space, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { HddOutlined } from "@ant-design/icons";
import type { LXCAttachedDisk } from "@/types/container/lxc_volume";
import { formatBytes, formatDateTime } from "@/utils/format";

/** 构建磁盘表格列 */
export function diskColumns(opts: {
  busy: string;
  onMount: (disk: LXCAttachedDisk) => void;
  onDetach: (disk: LXCAttachedDisk) => void;
  onRemove: (disk: LXCAttachedDisk) => void;
}): ColumnsType<LXCAttachedDisk> {
  const { busy, onMount, onDetach, onRemove } = opts;
  return [
    {
      title: "磁盘",
      dataIndex: "name",
      width: 120,
      render: (v: string) => (
        <Space size={4}>
          <HddOutlined />
          <span className="pm-mono">{v}</span>
        </Space>
      ),
    },
    {
      title: "宿主机目录",
      dataIndex: "path",
      width: 360,
      render: (v: string) => <span className="pm-mono">{v}</span>,
    },
    {
      title: "容器内路径",
      dataIndex: "target",
      width: 150,
      render: (v: string, row) =>
        row.attached ? <Tag color="green">{v}</Tag> : <Tag>未挂载</Tag>,
    },
    {
      title: "已用",
      dataIndex: "used_bytes",
      width: 100,
      render: (v: number) => formatBytes(v),
    },
    {
      title: "创建时间",
      dataIndex: "created_unix",
      width: 160,
      render: (v: number) => (v ? formatDateTime(v * 1000) : "-"),
    },
    {
      title: "操作",
      key: "actions",
      width: 180,
      render: (_, row) => (
        <Space size={4}>
          {row.attached ? (
            <Button
              size="small"
              loading={busy === `detach:${row.name}`}
              onClick={() => onDetach(row)}
            >
              卸载
            </Button>
          ) : (
            <Button
              size="small"
              type="primary"
              ghost
              onClick={() => onMount(row)}
            >
              挂载
            </Button>
          )}
          {!row.attached && (
            <Popconfirm
              title={`删除磁盘 ${row.name}？`}
              description="目录及其中数据会一并删除，且不可恢复。"
              okText="删除"
              okType="danger"
              cancelText="取消"
              onConfirm={() => onRemove(row)}
            >
              <Button
                size="small"
                danger
                loading={busy === `remove:${row.name}`}
              >
                删除
              </Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];
}
