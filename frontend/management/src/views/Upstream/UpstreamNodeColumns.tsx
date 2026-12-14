/** 后端节点列表列定义（工厂函数，回调由页面注入） */

import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { ApiOutlined, DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { UpstreamNodeItem } from "@/types/manager/network/response";
import { renderOnline, renderStatus } from "./upstreamStatus";

interface UpstreamNodeColumnsOptions {
  onEdit: (record: UpstreamNodeItem) => void; /** 编辑回调（必填） */
  onDelete: (record: UpstreamNodeItem) => void; /** 删除回调（必填） */
  onCheck: (record: UpstreamNodeItem) => void; /** 单节点检测回调（必填） */
  checkingUuid: string | null; /** 正在检测的节点UUID（行内按钮 loading） */
}

/** 来源应用标签：商店应用自动创建 / 手工创建 */
function renderAppIdent(v?: string) {
  return v ? (
    <Tooltip title="商店应用安装时自动创建">
      <Tag color="blue">{v}</Tag>
    </Tooltip>
  ) : (
    <Tag>手工</Tag>
  );
}

function renderActions(
  options: UpstreamNodeColumnsOptions,
): ColumnsType<UpstreamNodeItem>[number]["render"] {
  return (_, record) => (
    <Space size={4}>
      <Button
        type="link"
        size="small"
        icon={<ApiOutlined />}
        loading={options.checkingUuid === record.uuid}
        onClick={() => options.onCheck(record)}
      >
        检测
      </Button>
      <Button
        type="link"
        size="small"
        icon={<EditOutlined />}
        onClick={() => options.onEdit(record)}
      >
        编辑
      </Button>
      <Popconfirm
        title="确定删除该节点吗？（被上游绑定时将拒绝删除）"
        onConfirm={() => options.onDelete(record)}
      >
        <Button type="link" size="small" danger icon={<DeleteOutlined />}>
          删除
        </Button>
      </Popconfirm>
    </Space>
  );
}

export function UpstreamNodeColumns(
  options: UpstreamNodeColumnsOptions,
): ColumnsType<UpstreamNodeItem> {
  return [
    { title: "名称", dataIndex: "name", width: 160 },
    {
      title: "协议",
      dataIndex: "protocol",
      width: 80,
      render: (v?: string) => <Tag>{v || "http"}</Tag>,
    },
    {
      title: "地址",
      width: 220,
      render: (_, r) => (
        <code>
          {r.address}:{r.port}
        </code>
      ),
    },
    {
      title: "在线状态",
      dataIndex: "online",
      width: 100,
      render: renderOnline,
    },
    { title: "状态", dataIndex: "status", width: 80, render: renderStatus },
    {
      title: "来源应用",
      dataIndex: "app_ident",
      width: 150,
      render: renderAppIdent,
    },
    { title: "备注", dataIndex: "remark", ellipsis: true },
    { title: "操作", width: 210, render: renderActions(options) },
  ];
}
