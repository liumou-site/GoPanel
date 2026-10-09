/** 路由表标签页：筛选 + 列表 + 新增 / 删除 */
import { useState } from "react";
import { Button, Space, Table, Tag, message } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { deleteRouteRule } from "@/api/route";
import type { RouteDevice, RouteRule } from "@/types/route/response";
import type { RouteFiltersValue } from "@/hooks/useRoute";
import { reportError } from "@/utils/error";
import { RouteColumns } from "./RouteColumns";
import RouteFilters from "./RouteFilters";
import RouteFormModal from "./RouteFormModal";

interface Props {
  rows: RouteRule[]; /** 已过滤的路由 */
  tables: string[]; /** 表清单 */
  devices: RouteDevice[]; /** 网卡清单 */
  filters: RouteFiltersValue; /** 当前筛选条件 */
  loading: boolean; /** 加载中 */
  writable: boolean; /** 是否可写 */
  onFilterChange: (patch: Partial<RouteFiltersValue>) => void;
  onRefresh: () => void;
}

export default function RoutesTab({
  rows,
  tables,
  devices,
  filters,
  loading,
  writable,
  onFilterChange,
  onRefresh,
}: Props) {
  const [open, setOpen] = useState(false);

  const handleDelete = async (row: RouteRule) => {
    try {
      await deleteRouteRule({
        family: row.family,
        table: row.table,
        destination: row.destination,
        gateway: row.gateway,
        device: row.device,
      });
      message.success("路由已删除");
      onRefresh();
    } catch (err) {
      message.error(reportError(err, "删除路由失败"));
    }
  };

  return (
    <div>
      <Space wrap className="rt-toolbar">
        <Button
          type="primary"
          icon={<PlusOutlined />}
          disabled={!writable}
          onClick={() => setOpen(true)}
        >
          新增路由
        </Button>
        {!writable && <Tag color="orange">权限不足，仅可查看</Tag>}
      </Space>
      <RouteFilters
        value={filters}
        tables={tables}
        loading={loading}
        onChange={onFilterChange}
        onRefresh={onRefresh}
      />
      <Table<RouteRule>
        rowKey={(r) => r.id}
        size="small"
        loading={loading}
        columns={RouteColumns({ writable, onDelete: handleDelete })}
        dataSource={rows}
        pagination={{ pageSize: 20, showSizeChanger: true }}
        scroll={{ x: 1200 }}
        locale={{ emptyText: "暂无路由，点击「新增路由」添加静态路由" }}
      />
      <RouteFormModal
        open={open}
        devices={devices}
        onCancel={() => setOpen(false)}
        onSuccess={() => {
          setOpen(false);
          onRefresh();
        }}
      />
    </div>
  );
}
