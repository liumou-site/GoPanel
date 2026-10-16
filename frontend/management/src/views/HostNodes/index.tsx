/** 多主机节点管理页：本机接入、节点 CRUD、状态监控、注册命令、资源切换入口 */
import { useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Table, message } from "antd";
import PageTitle from "@/components/PageTitle";
import type { HostNodeFormData } from "@/types/host/request";
import type { HostNodeItem } from "@/types/host/response";
import { useNode } from "@/context/NodeContext";
import { currentPanelURL } from "@/utils/panelURL";
import { reportError } from "@/utils/error";
import { useHostNodes } from "@/hooks/useHostNodes";
import { buildHostNodeColumns } from "./HostNodeColumns";
import HostNodeForm from "./HostNodeForm";
import HostNodesToolbar from "./HostNodesToolbar";
import NodeJoinModal from "./NodeJoinModal";
import NodeMonitorDrawer from "./NodeMonitorDrawer";
import AgentPanel from "./AgentPanel";
import "./hostnodes.css";

/** 注册命令弹窗的目标节点 */
interface JoinTarget {
  uuid: string;
  name: string;
}

export default function ManagerHostNodes() {
  const nodes = useHostNodes();
  const { switchNode, reload: reloadNodes } = useNode();
  const navigate = useNavigate();
  const [formOpen, setFormOpen] = useState(false);
  const [editRecord, setEditRecord] = useState<HostNodeItem | null>(null);
  const [joinTarget, setJoinTarget] = useState<JoinTarget | null>(null);
  const [monitorTarget, setMonitorTarget] = useState<HostNodeItem | null>(null);
  const [issuing, setIssuing] = useState(false);
  /**
   * 本次会话内签发过的一次性令牌明文（uuid → token）。
   * 服务端不存明文，刷新页面即失效——这正是「令牌只能看一次」的体现。
   */
  const [issued, setIssued] = useState<Record<string, string>>({});
  /** 勾选的节点（批量升级的目标范围） */
  const [selectedUuids, setSelectedUuids] = useState<string[]>([]);
  const isEdit = !!editRecord?.uuid;

  /** 当前访问的面板地址：注册命令里的主节点地址 */
  const master = useMemo(() => currentPanelURL(), []);

  const handleSubmit = async (values: HostNodeFormData) => {
    try {
      const { uuid, token } = await nodes.submit(editRecord?.uuid, values);
      setFormOpen(false);
      await reloadNodes();
      // 新节点会签发一次性令牌：立刻弹注册命令，别让用户再去别处找
      if (token && uuid) {
        setIssued((prev) => ({ ...prev, [uuid]: token }));
        setJoinTarget({ uuid, name: values.name });
      }
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };

  /** 重新签发令牌并刷新弹窗里的命令（旧令牌立即失效） */
  const handleIssue = async () => {
    const target = joinTarget;
    if (!target) return;
    const record = nodes.rows.find((item) => item.uuid === target.uuid);
    if (!record) {
      message.error("节点已不存在，请刷新列表");
      return;
    }
    setIssuing(true);
    try {
      const token = await nodes.resetToken(record);
      if (token) {
        setIssued((prev) => ({ ...prev, [target.uuid]: token }));
      }
    } catch (err) {
      message.error(reportError(err, "签发令牌失败"));
    } finally {
      setIssuing(false);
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
      <AgentPanel />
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
        onAdd={() => {
          setEditRecord(null);
          setFormOpen(true);
        }}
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
          onJoinCommand: (record) =>
            setJoinTarget({ uuid: record.uuid, name: record.name }),
          onManage: handleManage,
          onEdit: (record) => {
            setEditRecord(record);
            setFormOpen(true);
          },
          onDelete: nodes.remove,
        })}
        dataSource={nodes.rows}
        size="small"
        scroll={{ x: 1280 }}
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
                remark: editRecord.remark || "",
              }
            : { name: "", address: "", remark: "" }
        }
        onCancel={() => setFormOpen(false)}
        onSubmit={handleSubmit}
      />
      <NodeJoinModal
        open={!!joinTarget}
        nodeName={joinTarget?.name || "目标节点"}
        master={master}
        token={joinTarget ? issued[joinTarget.uuid] || "" : ""}
        issuing={issuing}
        onIssue={handleIssue}
        onClose={() => setJoinTarget(null)}
      />
      {/* key 按节点重挂载：切换监控对象时清空上一台的曲线与实时值，避免数据串台 */}
      <NodeMonitorDrawer
        key={monitorTarget?.uuid || "none"}
        node={monitorTarget}
        onClose={() => setMonitorTarget(null)}
      />
    </div>
  );
}
