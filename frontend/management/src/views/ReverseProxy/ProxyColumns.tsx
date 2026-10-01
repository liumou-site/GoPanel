/** 网站管理列表表格列定义 */
import { Button, Popconfirm, Space, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  CloudUploadOutlined,
  DeleteOutlined,
  EditOutlined,
  EyeOutlined,
} from "@ant-design/icons";
import type { ProxyItem } from "@/types/manager/network/response";

const lbMap: Record<string, string> = {
  round_robin: "轮询",
  ip_hash: "IP哈希",
  least_conn: "最少连接",
};

/** 网站类型映射 */
export const siteTypeMap: Record<string, { label: string; color: string }> = {
  reverse: { label: "反向代理", color: "blue" },
  static: { label: "静态网站", color: "green" },
  sub_site: { label: "子网站", color: "purple" },
  tcp_udp: { label: "TCP/UDP 代理", color: "orange" },
};

interface ReverseProxyColumnsProps {
  onView: (record: ProxyItem) => void; /** 查看详情回调（必填） */
  onEdit: (record: ProxyItem) => void; /** 编辑回调（必填） */
  onDelete: (record: ProxyItem) => void; /** 删除回调（必填） */
  onPreview: (record: ProxyItem) => void; /** 配置预览回调（必填） */
  onDeploy: (record: ProxyItem) => void; /** 站点配置落盘回调（必填） */
}

export function getReverseProxyColumns({
  onView,
  onEdit,
  onDelete,
  onPreview,
  onDeploy,
}: ReverseProxyColumnsProps): ColumnsType<ProxyItem> {
  return [
    { title: "ID", dataIndex: "id", width: 70 },
    { title: "名称", dataIndex: "name", width: 140 },
    {
      title: "类型",
      dataIndex: "type",
      width: 110,
      render: (v: string) => {
        const t = siteTypeMap[v] || siteTypeMap.reverse;
        return <Tag color={t.color}>{t.label}</Tag>;
      },
    },
    { title: "监听端口", dataIndex: "listen_port", width: 90 },
    {
      title: "域名",
      dataIndex: "domain",
      width: 140,
      render: (v: string) => v || <Tag>不限</Tag>,
    },
    { title: "路径", dataIndex: "path", width: 100 },
    { title: "协议", dataIndex: "protocol", width: 70 },
    {
      title: "负载均衡",
      dataIndex: "load_balance",
      width: 100,
      render: (v: string) => lbMap[v] || v,
    },
    {
      title: "已绑定上游",
      dataIndex: "upstream_count",
      width: 90,
      render: (v: number) => <Tag color="blue">{v || 0}</Tag>,
    },
    {
      title: "SSL 证书",
      dataIndex: "ssl_cert_name",
      width: 140,
      render: (v: string, record) => {
        if (record.ssl_enabled !== "on" && record.protocol !== "https") {
          return <Tag>未启用</Tag>;
        }
        if (v) return <Tag color="blue">{v}</Tag>;
        return <Tag color="orange">内置自签</Tag>;
      },
    },
    {
      title: "状态",
      dataIndex: "status",
      width: 80,
      render: (v: string) => (
        <Tag color={v === "enabled" ? "green" : "default"}>
          {v === "enabled" ? "启用" : "禁用"}
        </Tag>
      ),
    },
    {
      title: "落盘",
      width: 90,
      render: (_, record) =>
        record.conf_file ? (
          <Tooltip title={`已部署：${record.conf_file}`} placement="topLeft">
            <Tag color="green" style={{ cursor: "default" }}>
              已部署
            </Tag>
          </Tooltip>
        ) : (
          <Tag>未部署</Tag>
        ),
    },
    {
      title: "操作",
      width: 280,
      render: (_, record) => (
        <Space size={4}>
          <Button
            type="link"
            size="small"
            icon={<EyeOutlined />}
            onClick={() => onView(record)}
          >
            查看
          </Button>
          <Button type="link" size="small" onClick={() => onPreview(record)}>
            预览
          </Button>
          <Tooltip title="将站点配置写入目标 Web 服务并重载">
            <Button
              type="link"
              size="small"
              icon={<CloudUploadOutlined />}
              onClick={() => onDeploy(record)}
            >
              落盘
            </Button>
          </Tooltip>
          <Button
            type="link"
            size="small"
            icon={<EditOutlined />}
            onClick={() => onEdit(record)}
          >
            编辑
          </Button>
          <Popconfirm
            title="确定删除该网站吗？"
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
}

export default getReverseProxyColumns;
