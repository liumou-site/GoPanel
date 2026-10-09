/** 路由表列定义 */
import { Popconfirm, Tag, Button } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined } from "@ant-design/icons";
import type { RouteRule } from "@/types/route/response";

interface Params {
  writable: boolean; /** 是否可写（权限不足时禁用删除） */
  onDelete: (row: RouteRule) => void; /** 删除回调 */
}

/** 作用域展示色（默认网关最显眼，直连路由次之） */
function scopeTag(scope: string) {
  switch (scope) {
    case "universe":
      return <Tag color="blue">全局</Tag>;
    case "link":
      return <Tag color="cyan">直连</Tag>;
    case "host":
      return <Tag>主机</Tag>;
    default:
      return scope ? <Tag>{scope}</Tag> : "-";
  }
}

export function RouteColumns({
  writable,
  onDelete,
}: Params): ColumnsType<RouteRule> {
  return [
    {
      title: "地址族",
      dataIndex: "family",
      width: 80,
      render: (v: string) => <Tag>{v === "ipv6" ? "IPv6" : "IPv4"}</Tag>,
    },
    { title: "表", dataIndex: "table", width: 90 },
    {
      title: "目标",
      dataIndex: "destination",
      render: (v: string) =>
        v === "default" ? <Tag color="gold">默认路由</Tag> : v,
    },
    {
      title: "网关",
      dataIndex: "gateway",
      render: (v: string) => v || "-",
    },
    {
      title: "网卡",
      dataIndex: "device",
      width: 100,
      render: (v: string) => v || "-",
    },
    {
      title: "度量",
      dataIndex: "metric",
      width: 70,
      render: (v: number) => v || "-",
    },
    {
      title: "作用域",
      dataIndex: "scope",
      width: 90,
      render: (v: string) => scopeTag(v),
    },
    {
      title: "来源",
      dataIndex: "protocol",
      width: 90,
      render: (v: string) => (v === "kernel" ? <Tag>内核</Tag> : v || "-"),
    },
    {
      title: "管理",
      dataIndex: "managed",
      width: 80,
      render: (v: boolean) =>
        v ? <Tag color="green">可管理</Tag> : <Tag>系统</Tag>,
    },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, row) =>
        row.managed ? (
          <Popconfirm
            title="确定删除该路由吗？"
            description="删除后该网段将失去这条选路规则，可能立即影响连通性。"
            okButtonProps={{ danger: true }}
            onConfirm={() => onDelete(row)}
          >
            <Button
              type="link"
              danger
              size="small"
              icon={<DeleteOutlined />}
              disabled={!writable}
            >
              删除
            </Button>
          </Popconfirm>
        ) : (
          <span className="rt-muted">内核维护</span>
        ),
    },
  ];
}
