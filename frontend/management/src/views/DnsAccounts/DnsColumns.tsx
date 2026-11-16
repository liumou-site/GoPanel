import type { ColumnsType } from "antd/es/table";
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import { ApiOutlined, DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { DNSAccountItem } from "@/types/dns/account/response";
import { formatCheckedAt } from "./conn";

/** 连接状态标签配色 */
const connColors: Record<string, string> = {
  ok: "success",
  fail: "error",
  unknown: "default",
};

/** DNS 账号表格列定义（自 index.tsx 拆分） */
export function DnsColumns(opts: {
  onEdit: (record: DNSAccountItem) => void; /** 编辑账号回调 */
  onDelete: (record: DNSAccountItem) => void; /** 删除账号回调 */
  onCheck: (record: DNSAccountItem) => void; /** 连通性检测回调 */
  checkingId: string | null; /** 正在检测的账号 UUID（行内按钮 loading） */
}): ColumnsType<DNSAccountItem> {
  const { onEdit, onDelete, onCheck, checkingId } = opts;
  const columns: ColumnsType<DNSAccountItem> = [
    { title: "名称", dataIndex: "name", width: 160 },
    {
      title: "厂商",
      dataIndex: "provider_name",
      width: 150,
      render: (v: string) => <Tag color="blue">{v}</Tag>,
    },
    {
      title: "证书平台",
      dataIndex: "cert_provider_name",
      width: 150,
      render: (v: string, record) => (
        <Space orientation="vertical" size={0}>
          <Tag color="geekblue">{v || "ACME 标准协议"}</Tag>
          {record.cert_endpoint && (
            <Tooltip title={record.cert_endpoint}>
              <span className="dns-endpoint">自定义目录</span>
            </Tooltip>
          )}
        </Space>
      ),
    },
    {
      title: "AccessKey / ID",
      dataIndex: "access_key_mask",
      render: (v: string) => v || "-",
    },
    {
      title: "密钥",
      dataIndex: "secret_mask",
      width: 120,
      render: (v: string, record) => {
        if (record.has_secret) return <Tag color="green">已配置</Tag>;
        if (record.has_token) return <Tag color="green">Token 已配置</Tag>;
        return <Tag>未配置</Tag>;
      },
    },
    {
      title: "地域",
      dataIndex: "region",
      width: 120,
      render: (v: string) => v || "-",
    },
    {
      title: "状态",
      dataIndex: "enabled",
      width: 80,
      render: (v: string) => (
        <Tag color={v === "on" ? "green" : "default"}>
          {v === "on" ? "启用" : "停用"}
        </Tag>
      ),
    },
    {
      title: "连接",
      dataIndex: "conn_status",
      width: 150,
      render: (v: string, record) => (
        <Space orientation="vertical" size={0}>
          <Tooltip title={record.conn_message || "尚未发起连接检测"}>
            <Tag color={connColors[v] || "default"}>
              {record.conn_status_name || "未检测"}
            </Tag>
          </Tooltip>
          <span className="dns-endpoint">
            {formatCheckedAt(record.conn_checked)}
            {record.conn_checked && record.conn_latency >= 0
              ? ` · ${record.conn_latency}ms`
              : ""}
          </span>
        </Space>
      ),
    },
    {
      title: "操作",
      width: 200,
      render: (_, record) => (
        <Space size={4}>
          <Button
            type="link"
            size="small"
            icon={<ApiOutlined />}
            loading={checkingId === record.uuid}
            onClick={() => onCheck(record)}
          >
            检测
          </Button>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="确定删除该 DNS 账号吗？"
            onConfirm={() => onDelete(record)}
          >
            <Button type="link" size="small" danger icon={<DeleteOutlined />}>
              删除
            </Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];
  return columns;
}
