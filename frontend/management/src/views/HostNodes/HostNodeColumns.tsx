/** 主机节点列表列定义 */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { CloudUploadOutlined, EditOutlined } from "@ant-design/icons";
import type { HostNodeItem } from "@/types/host/response";
import { formatDateTime } from "@/utils/format";
import "./hostnodes.css";

interface ColumnHandlers {
  checking: boolean; /** 正在检查连通性状态（用于 loading） */
  onCheck: (r: HostNodeItem) => void; /** 检查节点连通性回调 */
  onPush: (r: HostNodeItem) => void; /** 推送配置回调 */
  onEdit: (r: HostNodeItem) => void; /** 编辑节点回调 */
  onDelete: (r: HostNodeItem) => void; /** 删除节点回调 */
}

export function buildHostNodeColumns(
  h: ColumnHandlers,
): ColumnsType<HostNodeItem> {
  return [
    { title: "名称", dataIndex: "name", key: "name" },
    {
      title: "地址",
      dataIndex: "address",
      key: "address",
      render: (v: string) => <code>{v}</code>,
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      render: (v: string, r) => (
        <Tooltip
          title={
            r.last_check_at
              ? `最后检查: ${formatDateTime(r.last_check_at * 1000)}`
              : "尚未检查"
          }
        >
          <Tag
            className="hostnode-status-tag"
            color={
              v === "online" ? "green" : v === "offline" ? "red" : "default"
            }
          >
            {v === "online" ? "在线" : v === "offline" ? "离线" : "未知"}
          </Tag>
        </Tooltip>
      ),
    },
    {
      title: "版本",
      dataIndex: "version",
      key: "version",
      render: (v: string) => v || "-",
    },
    {
      title: "系统",
      key: "platform",
      render: (_, r) => (r.os ? `${r.os}/${r.arch}` : "-"),
    },
    {
      title: "操作",
      key: "actions",
      render: (_, r) => (
        <Space>
          <Button
            size="small"
            onClick={() => h.onCheck(r)}
            loading={h.checking}
          >
            检查
          </Button>
          <Button
            size="small"
            icon={<CloudUploadOutlined />}
            onClick={() => h.onPush(r)}
          >
            推送配置
          </Button>
          <Button
            size="small"
            icon={<EditOutlined />}
            onClick={() => h.onEdit(r)}
          >
            编辑
          </Button>
          <Popconfirm title="确认删除该节点？" onConfirm={() => h.onDelete(r)}>
            <Button size="small" danger>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
}
