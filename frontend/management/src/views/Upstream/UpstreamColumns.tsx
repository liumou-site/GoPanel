/** 上游列表列定义（工厂函数，回调由页面注入） */

import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { ApiOutlined, DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { UpstreamItem } from "@/types/manager/network/response";
import { renderStatus, renderOnline } from "./upstreamStatus";

/** 负载均衡策略中文标签（策略归上游组，网站不再单独配置） */
const LOAD_BALANCE_LABELS: Record<string, string> = {
  round_robin: "轮询",
  ip_hash: "IP 哈希",
  least_conn: "最少连接",
  random: "随机",
};

interface UpstreamColumnsOptions {
  onEdit: (record: UpstreamItem) => void; /** 编辑回调（必填） */
  onDelete: (record: UpstreamItem) => void; /** 删除回调（必填） */
  onCheck: (record: UpstreamItem) => void; /** 单组健康检测回调（必填） */
  checkingUuid: string | null; /** 正在检测的上游UUID（行内按钮 loading） */
}

/** 展示节点 dial 汇总与节点数（组上已无单节点兼容字段） */
function renderNodes(_: unknown, r: UpstreamItem) {
  return (
    <Tooltip title={r.dial || "未配置后端节点"}>
      <span>
        <code>{r.dial || "-"}</code>
        {(r.node_count || 0) > 1 ? (
          <Tag style={{ marginLeft: 6 }}>{r.node_count} 节点</Tag>
        ) : null}
      </span>
    </Tooltip>
  );
}

function renderActions(
  options: UpstreamColumnsOptions,
): ColumnsType<UpstreamItem>[number]["render"] {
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
        title="确定删除该上游吗？"
        onConfirm={() => options.onDelete(record)}
      >
        <Button type="link" size="small" danger icon={<DeleteOutlined />}>
          删除
        </Button>
      </Popconfirm>
    </Space>
  );
}

export function UpstreamColumns(
  options: UpstreamColumnsOptions,
): ColumnsType<UpstreamItem> {
  return [
    { title: "名称", dataIndex: "name", width: 140 },
    { title: "后端节点", width: 240, render: renderNodes },
    { title: "协议", dataIndex: "protocol", width: 80 },
    {
      title: "负载均衡",
      dataIndex: "load_balance",
      width: 110,
      render: (value: string) =>
        LOAD_BALANCE_LABELS[value || "round_robin"] || value || "轮询",
    },
    { title: "默认权重", dataIndex: "weight", width: 80 },
    {
      title: "在线状态",
      dataIndex: "online",
      width: 100,
      render: renderOnline,
    },
    { title: "状态", dataIndex: "status", width: 80, render: renderStatus },
    { title: "操作", width: 190, render: renderActions(options) },
  ];
}
