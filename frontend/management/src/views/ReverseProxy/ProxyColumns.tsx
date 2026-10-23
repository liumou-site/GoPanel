/** 网站管理列表表格列定义 */
import { Button, Popconfirm, Space, Switch, Tag, Tooltip } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, EditOutlined } from "@ant-design/icons";
import type { ProxyItem } from "@/types/manager/network/proxy";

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
  onView: (record: ProxyItem) => void; /** 查看详情回调（必填，点击名称触发） */
  onEdit: (record: ProxyItem) => void; /** 编辑回调（必填） */
  onDelete: (record: ProxyItem) => void; /** 删除回调（必填） */
  onToggle: (
    record: ProxyItem,
    active: boolean,
  ) => void; /** 启停回调（必填） */
  /** 是否展示「节点」列（综合视图下需要标明每条资源属于哪台机器） */
  showNode?: boolean;
}

export function getReverseProxyColumns({
  onView,
  onEdit,
  onDelete,
  onToggle,
  showNode,
}: ReverseProxyColumnsProps): ColumnsType<ProxyItem> {
  const nodeColumn: ColumnsType<ProxyItem>[number] = {
    title: "节点",
    dataIndex: "node_name",
    key: "node_name",
    width: 130,
    render: (value: string) => (
      <Tag color={!value || value === "主节点" ? "default" : "blue"}>
        {value || "主节点"}
      </Tag>
    ),
  };
  return [
    ...(showNode ? [nodeColumn] : []),
    {
      title: "名称",
      dataIndex: "name",
      width: 140,
      render: (v: string, record) => (
        <Tooltip title="点击查看网站详情">
          <Button type="link" size="small" onClick={() => onView(record)}>
            {v}
          </Button>
        </Tooltip>
      ),
    },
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
      title: "上游",
      dataIndex: "upstream_uuid",
      width: 90,
      render: (v: string) =>
        v ? <Tag color="blue">已绑定</Tag> : <Tag>未绑定</Tag>,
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
      width: 90,
      render: (_, record) => {
        const active = record.status === "enabled";
        return (
          <Tooltip
            title={
              active ? "已启用，点击停用（配置改名下线）" : "已停用，点击启用"
            }
          >
            <span>
              <Switch
                size="small"
                checked={active}
                onChange={(checked) => onToggle(record, checked)}
              />
            </span>
          </Tooltip>
        );
      },
    },
    {
      title: "操作",
      width: 160,
      render: (_, record) => (
        <Space size={4}>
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
            description="将同时删除其站点配置文件并重载服务"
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
