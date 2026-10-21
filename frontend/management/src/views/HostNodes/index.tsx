/** 多主机节点管理页：本机接入、接入审批、节点编辑、状态监控、资源切换入口 */
import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import type { HostNodeFormData } from "@/types/host/request";
import type { HostNodeItem } from "@/types/host/response";
import { useNode } from "@/context/NodeContext";
import { reportError } from "@/utils/error";
import { useHostNodes } from "@/hooks/useHostNodes";
import { useNodeAgent } from "@/hooks/useNodeAgent";
import { buildHostNodeColumns } from "./HostNodeColumns";
import HostNodeForm from "./HostNodeForm";
import HostNodesToolbar from "./HostNodesToolbar";
import NodeMonitorDrawer from "./NodeMonitorDrawer";
import AgentPanel from "./AgentPanel";
import ApplyPanel from "./ApplyPanel";
import "./hostnodes.css";

export default function ManagerHostNodes() {
  const nodes = useHostNodes();
  const agent = useNodeAgent();
  const { switchNode, reload: reloadNodes } = useNode();
  /** 本机已被上级纳管（已领到 API Key）：不再接收其他节点加入，最多两级 */
  const childMode = Boolean(agent.self?.configured);
  const navigate = useNavigate();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<HostNodeItem | null>(null);
  const [monitorTarget, setMonitorTarget] = useState<HostNodeItem | null>(null);
  /** 勾选的节点（批量升级的目标范围） */
  const [selectedUuids, setSelectedUuids] = useState<string[]>([]);

  /** 编辑已注册节点（名称/地址/备注；凭据不走表单） */
  const handleEditSubmit = async (values: HostNodeFormData) => {
    if (!editRecord) return;
    try {
      await nodes.submit(editRecord.uuid, values);
      setFormOpen(false);
      await reloadNodes();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  /** 切换到该节点并跳到资源页：节点管理 → 资源管理的入口 */
  const handleManage = (record: HostNodeItem) => {
    switchNode(record.uuid);
    navigate("/manager/proxy");
  };

  /** 批量升级：勾选优先，未勾选时由服务端自动挑选可升级节点 */
  const handleUpgrade = async () => {
    const result = await nodes.upgrade(selectedUuids);
    if (result) {
      setSelectedUuids([]);
    }
  };

  return (
    <div>
      <PageTitle title="主机节点管理" />
      <AgentPanel agent={agent} />
      <ApplyPanel
        applies={nodes.applies}
        loading={nodes.appliesLoading}
        onApprove={(record) => void nodes.approveApply(record)}
        onReject={(record, remark) => void nodes.rejectApply(record, remark)}
        onRefresh={() => void nodes.loadApplies()}
        childMode={childMode}
      />
      <HostNodesToolbar
        searchName={nodes.searchName}
        statusFilter={nodes.statusFilter}
        checking={nodes.checking}
        checkingUpgrade={nodes.checkingUpgrade}
        upgrading={nodes.upgrading}
        selectedCount={selectedUuids.length}
        onSearchNameChange={nodes.setSearchName}
        onStatusChange={nodes.setStatusFilter}
        onSearch={nodes.search}
        onCheckAll={() => nodes.check()}
        onCheckUpgrade={() => nodes.checkUpgradeAll()}
        onUpgrade={handleUpgrade}
        onRefresh={() => nodes.load()}
      />
      <Table
        rowKey="uuid"
        loading={nodes.loading}
        rowSelection={{
          selectedRowKeys: selectedUuids,
          onChange: (keys) => setSelectedUuids(keys as string[]),
          // 只允许勾选在线节点：离线节点的升级指令必然失败
          getCheckboxProps: (record) => ({
            disabled: record.status !== "online",
          }),
        }}
        columns={buildHostNodeColumns({
          checking: nodes.checking,
          upgrading: nodes.upgrading,
          onCheck: nodes.check,
          onPush: nodes.push,
          onUpgrade: (record) => void nodes.upgrade([record.uuid]),
          onMonitor: setMonitorTarget,
          onManage: handleManage,
          onEdit: (record) => {
            setEditRecord(record);
            setFormOpen(true);
          },
          onDelete: nodes.remove,
        })}
        dataSource={nodes.rows}
        size="small"
        scroll={{ x: 1180 }}
        locale={{
          emptyText:
            "还没有节点接入：让子节点在「本机接入」里填写本机地址并提交申请，通过后即出现在这里",
        }}
        pagination={{
          current: nodes.page,
          pageSize: nodes.pageSize,
          total: nodes.total,
          showTotal: (t) => `共 ${t} 条`,
          onChange: nodes.changePage,
        }}
      />
      {editRecord && (
        <HostNodeForm
          open={formOpen}
          record={{
            name: editRecord.name,
            address: editRecord.address,
            remark: editRecord.remark || "",
          }}
          onCancel={() => setFormOpen(false)}
          onSubmit={handleEditSubmit}
        />
      )}
      {/* key 按节点重挂载：切换监控对象时清空上一台的曲线与实时值，避免数据串台 */}
      <NodeMonitorDrawer
        key={monitorTarget?.uuid || "none"}
        node={monitorTarget}
        onClose={() => setMonitorTarget(null)}
      />
    </div>
  );
}
