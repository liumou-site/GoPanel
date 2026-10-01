/** 多主机节点管理页：节点 CRUD、状态监控、配置推送 */
import { useState } from "react";
import { Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import type { HostNodeFormData } from "@/types/host/request";
import type { HostNodeItem } from "@/types/host/response";
import { reportError } from "@/utils/error";
import { useHostNodes } from "@/hooks/useHostNodes";
import { buildHostNodeColumns } from "./HostNodeColumns";
import HostNodeForm from "./HostNodeForm";
import HostNodesToolbar from "./HostNodesToolbar";
import "./hostnodes.css";

export default function ManagerHostNodes() {
  const nodes = useHostNodes();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<HostNodeItem | null>(null);
  const isEdit = !!editRecord?.id;

  const handleSubmit = async (values: HostNodeFormData) => {
    try {
      await nodes.submit(editRecord?.id, values);
      setFormOpen(false);
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  return (
    <div>
      <PageTitle title="主机节点管理" />
      <HostNodesToolbar
        searchName={nodes.searchName}
        statusFilter={nodes.statusFilter}
        checking={nodes.checking}
        onSearchNameChange={nodes.setSearchName}
        onStatusChange={nodes.setStatusFilter}
        onSearch={nodes.search}
        onAdd={() => {
          setEditRecord(null);
          setFormOpen(true);
        }}
        onCheckAll={() => nodes.check()}
        onRefresh={() => nodes.load()}
      />
      <Table
        rowKey="id"
        loading={nodes.loading}
        columns={buildHostNodeColumns({
          checking: nodes.checking,
          onCheck: nodes.check,
          onPush: nodes.push,
          onEdit: (record) => {
            setEditRecord(record);
            setFormOpen(true);
          },
          onDelete: nodes.remove,
        })}
        dataSource={nodes.rows}
        size="small"
        pagination={{
          current: nodes.page,
          pageSize: nodes.pageSize,
          total: nodes.total,
          showTotal: (t) => `共 ${t} 条`,
          onChange: nodes.changePage,
        }}
      />
      <HostNodeForm
        open={formOpen}
        isEdit={isEdit}
        record={
          editRecord
            ? {
                name: editRecord.name,
                address: editRecord.address,
                token: "",
                remark: editRecord.remark || "",
              }
            : { name: "", address: "", token: "", remark: "" }
        }
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
    </div>
  );
}
