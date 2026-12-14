/** Docker / LXC 容器标签页：列表筛选 + 多选批量操作 + 更多下拉 */
import { reportError } from "@/utils/error";
import { App, Alert, Table, message } from "antd";
import { useState } from "react";
import { getDockerContainerDetail } from "@/api/container";
import {
  dockerContainerAction,
  removeDockerContainersBatch,
} from "@/api/container_ops";
import type { DockerContainerItem } from "@/types/container/response";
import ContainersToolbar from "./ContainersToolbar";
import ContainersBatchBar from "./ContainersBatchBar";
import { ContainersColumns } from "./ContainersColumns";
import ContainersTabModals from "./ContainersTabModals";
import { LXCCreateEntry } from "./LXCCreateEntry";
import { useContainerTabState } from "./useContainerTabState";
import { useContainerCapabilities } from "./useContainerCapabilities";
import "./container.css";

export default function ContainersTab({
  canCreate = true,
  canCreateLXC = false,
  canExport = true,
  canClean = true,
  defaultEngine = "",
  onGoImages,
}: {
  canCreate?: boolean;
  /** LXC 专用创建入口（选择镜像 → 预检 → 创建） */
  canCreateLXC?: boolean;
  canExport?: boolean;
  canClean?: boolean;
  /** 当前纳管引擎类型：列表筛选默认跟随它，引擎切换后自动同步重置 */
  defaultEngine?: string;
  /** 没有 LXC 镜像时跳到镜像 Tab 准备镜像 */
  onGoImages?: () => void;
} = {}) {
  const { modal } = App.useApp();
  /** LXC 创建入口：镜像选择弹窗 → 创建流程弹窗（两者在 LXCCreateEntry 内串联） */
  const [lxcCreateOpen, setLxcCreateOpen] = useState(false);
  const s = useContainerTabState(defaultEngine);
  const {
    rows,
    degraded,
    loading,
    name,
    status,
    showAll,
    engine,
    load,
    resetPage,
    pagination,
    stats,
    openTerminal,
    egressLoadingId,
    toggleEgress,
    selectedIds,
    setSelectedIds,
  } = s;
  const capabilities = useContainerCapabilities(engine || defaultEngine);
  const runAction = async (id: string, action: string) => {
    try {
      await dockerContainerAction(id, action);
      message.success("操作成功");
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };
  const act = (id: string, action: string) => {
    if (action === "kill") {
      modal.confirm({
        title: "确认强制终止容器？",
        content: "将立即发送 SIGKILL，容器内未落盘的数据可能丢失。",
        okText: "强制终止",
        okType: "danger",
        cancelText: "取消",
        onOk: () => runAction(id, action),
      });
      return;
    }
    void runAction(id, action);
  };
  /** 批量操作 */
  const batchAct = async (action: string) => {
    if (selectedIds.length === 0) return;
    for (const id of selectedIds) {
      await runAction(String(id), action);
    }
    setSelectedIds([]);
  };
  /** 批量删除：后台任务逐条 force 删除并立即返回 task_id；弹窗可关，进度见任务中心 */
  const batchRemove = async () => {
    const ids = selectedIds.map(String);
    try {
      const { task_id } = await removeDockerContainersBatch(ids);
      s.removeTask.open(task_id, `删除容器 [${ids.length} 个]`);
      setSelectedIds([]);
    } catch (err) {
      message.error(reportError(err, "创建批量删除任务失败"));
    }
  };
  /** 容器日志（弹窗实时流查看） */
  const showLogs = (r: DockerContainerItem) => {
    s.setLogName(r.name);
    s.setLogId(r.id);
    s.setLogOpen(true);
  };
  /** 打开容器详情抽屉（失败时保留弹窗并提示原因） */
  const showDetail = async (r: DockerContainerItem) => {
    s.setDetailOpen(true);
    s.setDetail(null);
    s.setDetailLoading(true);
    try {
      s.setDetail(await getDockerContainerDetail(r.id));
    } catch (err) {
      message.error(reportError(err, "加载容器详情失败"));
      s.setDetailOpen(false);
    } finally {
      s.setDetailLoading(false);
    }
  };
  /** 单容器删除不可恢复，先弹确认；批量删除由批量栏的 Popconfirm 负责。 */
  const confirmRemove = (r: DockerContainerItem) => {
    modal.confirm({
      title: `确认删除容器 ${r.name}？`,
      content: "删除后容器及其可写层会一并移除，操作不可恢复。",
      okText: "删除",
      okType: "danger",
      cancelText: "取消",
      onOk: () => act(r.id, "remove"),
    });
  };
  const columns = ContainersColumns({
    onAction: act,
    onLogs: showLogs,
    onTerminal: openTerminal,
    onExport: s.openExport,
    onView: showDetail,
    onRename: s.setRenameTarget,
    onStop: s.setStopTarget,
    onUpdateRuntime: s.setRuntimeTarget,
    onResizeDisk: s.setDiskTarget,
    onManageDisks: s.setDataDiskTarget,
    onAdjustResources: s.setResourceTarget,
    onStartup: s.setStartupTarget,
    onBind: s.setBindTarget,
    onTemplate: s.setTemplateTarget,
    onClone: s.setCloneTarget,
    onExportImage: s.setArchiveExportTarget,
    onCommit: s.setCommitTarget,
    onRemove: confirmRemove,
    onEgressChange: toggleEgress,
    egressLoadingId,
    stats,
    canCommit: canExport,
    canExport,
    capabilities: capabilities.caps,
  });
  return (
    <div>
      <ContainersToolbar
        name={name}
        onNameChange={s.setName}
        status={status}
        onStatusChange={(v) => {
          s.setStatus(v);
          resetPage();
        }}
        engine={engine}
        onEngineChange={(v) => {
          s.setEngine(v);
          resetPage();
          load(name, v);
        }}
        onSearch={() => {
          resetPage();
          load();
        }}
        onRefresh={() => load()}
        showAll={showAll}
        onToggleAll={() => s.setShowAll(!showAll)}
        onCreate={() =>
          canCreate ? s.setCreateOpen(true) : setLxcCreateOpen(true)
        }
        onCleanTask={s.cleanTask.open}
        canCreate={canCreate || canCreateLXC}
        canExport={canExport}
        canClean={canClean}
      />
      {degraded.length > 0 && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 12 }}
          message="部分容器引擎本轮不可达"
          description={`以下引擎的容器没有出现在列表里：${degraded
            .map(
              (d) =>
                `${d.kind}${d.owner ? `（${d.owner}）` : ""} — ${d.reason}`,
            )
            .join("；")}`}
        />
      )}
      <Table
        rowKey="id"
        loading={loading}
        columns={columns}
        dataSource={rows}
        size="small"
        scroll={{ x: "max-content" }}
        rowSelection={{
          selectedRowKeys: selectedIds,
          onChange: setSelectedIds,
        }}
        pagination={pagination(rows.length)}
      />
      {/* 批量操作栏（有选中时悬浮在表格下方） */}
      {selectedIds.length > 0 && (
        <ContainersBatchBar
          count={selectedIds.length}
          onBatchAction={batchAct}
          onBatchRemove={batchRemove}
          onClear={() => setSelectedIds([])}
        />
      )}
      <ContainersTabModals state={s} />
      {/* LXC 创建入口：容器页直接创建，先选镜像再走预检 / 创建 / 启动确认 */}
      {canCreateLXC ? (
        <LXCCreateEntry
          open={lxcCreateOpen}
          onClose={() => setLxcCreateOpen(false)}
          onDone={() => s.load()}
          onGoImages={onGoImages}
        />
      ) : null}
    </div>
  );
}
