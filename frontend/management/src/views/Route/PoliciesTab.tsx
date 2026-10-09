/** 策略路由标签页：列表 + 新增 / 删除 */
import { useState } from "react";
import { Button, Popconfirm, Space, Table, Tag, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, PlusOutlined } from "@ant-design/icons";
import { deleteRoutePolicy } from "@/api/route";
import type { RoutePolicy } from "@/types/route/response";
import { reportError } from "@/utils/error";
import PolicyFormModal from "./PolicyFormModal";

interface Props {
  rows: RoutePolicy[]; /** 策略路由 */
  loading: boolean; /** 加载中 */
  writable: boolean; /** 是否可写 */
  onRefresh: () => void;
}

export default function PoliciesTab({
  rows,
  loading,
  writable,
  onRefresh,
}: Props) {
  const [open, setOpen] = useState(false);

  const handleDelete = async (row: RoutePolicy) => {
    try {
      await deleteRoutePolicy({
        family: row.family,
        priority: row.priority,
        from: row.from,
        to: row.to,
        fwmark: row.fwmark,
        table: row.table,
      });
      message.success("策略路由已删除");
      onRefresh();
    } catch (err) {
      message.error(reportError(err, "删除策略路由失败"));
    }
  };

  const columns: ColumnsType<RoutePolicy> = [
    { title: "优先级", dataIndex: "priority", width: 90 },
    {
      title: "地址族",
      dataIndex: "family",
      width: 80,
      render: (v: string) => <Tag>{v === "ipv6" ? "IPv6" : "IPv4"}</Tag>,
    },
    { title: "源地址", dataIndex: "from", render: (v: string) => v || "all" },
    { title: "目标地址", dataIndex: "to", render: (v: string) => v || "all" },
    {
      title: "标记",
      dataIndex: "fwmark",
      width: 100,
      render: (v: string) => v || "-",
    },
    { title: "动作", dataIndex: "action", width: 90 },
    { title: "查表", dataIndex: "table", width: 100 },
    {
      title: "操作",
      width: 90,
      fixed: "right",
      render: (_, row) =>
        row.suppress ? (
          <span className="rt-muted">内核维护</span>
        ) : (
          <Popconfirm
            title="确定删除该策略路由吗？"
            description="删除后按该条件选路的流量会退回默认路由表。"
            okButtonProps={{ danger: true }}
            onConfirm={() => handleDelete(row)}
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
        ),
    },
  ];

  return (
    <div>
      <Space wrap className="rt-toolbar">
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!writable}
          onClick={() => setOpen(true)}
        >
          新增策略
        </Button>
      </Space>
      <Table<RoutePolicy>
        rowKey={(r) => r.id}
        size="small"
        loading={loading}
        columns={columns}
        dataSource={rows}
        pagination={false}
        scroll={{ x: 900 }}
        locale={{ emptyText: "暂无策略路由（ip rule），点击「新增策略」添加" }}
      />
      <PolicyFormModal
        open={open}
        onCancel={() => setOpen(false)}
        onSuccess={() => {
          setOpen(false);
          onRefresh();
        }}
      />
    </div>
  );
}
