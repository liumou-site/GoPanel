/** Docker 容器标签页：列表筛选 + 多选批量操作 + 更多下拉 */
import { reportError } from "@/utils/error";
import ContainerLogViewer from "./ContainerLogViewer";
import { useCallback, useEffect, useState } from "react";
import { Alert, App, Modal, Table, message } from "antd";
import { getDockerContainerDetail, getDockerContainers } from "@/api/container";
import {
  dockerContainerAction,
  removeDockerContainersBatch,
} from "@/api/container_ops";
import type { DockerContainerDetail } from "@/types/container/detail";
import type {
  DockerContainerItem,
  DockerDegradedEngine,
} from "@/types/container/response";
type ContainerTarget = DockerContainerItem | null;
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import ContainersToolbar from "./ContainersToolbar";
import ContainersBatchBar from "./ContainersBatchBar";
import { ContainersColumns } from "./ContainersColumns";
import ContainerExportModal from "./ContainerExportModal";
import ContainerCreateModal from "./ContainerCreateModal";
import { useContainerTerminal } from "./useContainerTerminal";
import { useContainerExport } from "./useContainerExport";
import { useContainerEgress } from "./useContainerEgress";
import { useListPagination } from "./listPagination";
import {
  ContainerCommitModal,
  ContainerRenameModal,
} from "./ContainerMoreModals";
import ContainerProgress from "./ContainerProgress";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import "./container.css";
export default function ContainersTab({
  canCreate = true,
  canExport = true,
  canClean = true,
}: {
  canCreate?: boolean;
  canExport?: boolean;
  canClean?: boolean;
} = {}) {
  const { modal } = App.useApp();
  const [rows, setRows] = useState<DockerContainerItem[]>([]);
  const openTerminal = useContainerTerminal();
  // 本轮聚合列表里不可达的引擎端点（部分引擎失败不算整体失败，但要让用户看见）
  const [degraded, setDegraded] = useState<DockerDegradedEngine[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [status, setStatus] = useState<string | undefined>();
  const [showAll, setShowAll] = useState(true);
  const [engine, setEngine] = useState<string>("");
  const { egressLoadingId, toggleEgress } = useContainerEgress(setRows);
  const [logOpen, setLogOpen] = useState(false);
  const [logId, setLogId] = useState("");
  const [logName, setLogName] = useState("");
  const [selectedIds, setSelectedIds] = useState<React.Key[]>([]);
  // 受控分页：筛选后行数变少也要保留「每页条数」选择器（antd 默认在总数
  // 较小时会自动隐藏，曾导致筛选后分页大小设置消失，见 ISSUE #262）
  const { resetPage, pagination } = useListPagination("个容器");
  // 容器详情抽屉（ISSUE #11）：点击名称按需 inspect 单个容器
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerContainerDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  // 导出预览弹窗状态（useContainerExport：拉取内容 → 预览弹窗复制 / 下载）
  const {
    openExport,
    closeExport,
    reloadExport,
    exportTarget,
    exportDetail,
    exportContent,
    exportLoading,
    exportError,
  } = useContainerExport();
  // 创建容器：弹窗 → 后台任务（镜像拉取 + 创建 + 启动），进度弹窗轮询
  const [createOpen, setCreateOpen] = useState(false);
  // 「更多」操作：重命名 / 提交为镜像（弹窗目标容器）
  const [renameTarget, setRenameTarget] = useState<ContainerTarget>(null);
  const [commitTarget, setCommitTarget] = useState<ContainerTarget>(null);
  const load = useCallback(
    async (n = name, eng = engine) => {
      setLoading(true);
      try {
        // 指定状态筛选时强制包含全部容器，否则已停止容器无法命中
        const result = await getDockerContainers({
          name: n,
          all: status || showAll ? 1 : 0,
          status,
          engine: eng || undefined,
        });
        setRows(result.items);
        setDegraded(result.degraded ?? []);
      } catch (err) {
        message.error(reportError(err, "加载容器失败"));
      } finally {
        setLoading(false);
      }
    },
    [name, status, showAll, engine],
  );
  // 创建容器 / 清理容器的后台任务：弹窗 → 进度弹窗轮询（关闭后刷新列表）
  const createTask = useBackgroundTask(load);
  const cleanTask = useBackgroundTask(load);
  // 批量删除容器：后台任务逐条 force 删除，进度弹窗 / 任务中心可查
  const removeTask = useBackgroundTask(load);
  useEffect(() => {
    load("");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const act = async (id: string, action: string) => {
    try {
      await dockerContainerAction(id, action);
      message.success("操作成功");
      load();
    } catch (err) {
      message.error(reportError(err, "操作失败"));
    }
  };
  /** 批量操作 */
  const batchAct = async (action: string) => {
    if (selectedIds.length === 0) return;
    for (const id of selectedIds) {
      await act(String(id), action);
    }
    setSelectedIds([]);
  };
  /** 批量删除：后台任务逐条 force 删除并立即返回 task_id；弹窗可关，进度见任务中心 */
  const batchRemove = async () => {
    const ids = selectedIds.map(String);
    try {
      const { task_id } = await removeDockerContainersBatch(ids);
      removeTask.open(task_id, `删除容器 [${ids.length} 个]`);
      setSelectedIds([]);
    } catch (err) {
      message.error(reportError(err, "创建批量删除任务失败"));
    }
  };
  /** 容器日志（弹窗实时流查看） */
  const showLogs = (r: DockerContainerItem) => {
    setLogName(r.name);
    setLogId(r.id);
    setLogOpen(true);
  };
  /** 打开容器详情抽屉（失败时保留弹窗并提示原因） */
  const showDetail = async (r: DockerContainerItem) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      setDetail(await getDockerContainerDetail(r.id));
    } catch (err) {
      message.error(reportError(err, "加载容器详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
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
    onExport: openExport,
    onView: showDetail,
    onRename: setRenameTarget,
    onCommit: setCommitTarget,
    onRemove: confirmRemove,
    onEgressChange: toggleEgress,
    egressLoadingId,
    canCommit: canExport,
    canExport,
  });
  return (
    <div>
      <ContainersToolbar
        name={name}
        onNameChange={setName}
        status={status}
        onStatusChange={(v) => {
          setStatus(v);
          resetPage();
        }}
        engine={engine}
        onEngineChange={(v) => {
          setEngine(v);
          resetPage();
          load(name, v);
        }}
        onSearch={() => {
          resetPage();
          load();
        }}
        onRefresh={() => load()}
        showAll={showAll}
        onToggleAll={() => setShowAll(!showAll)}
        onCreate={() => setCreateOpen(true)}
        onCleanTask={cleanTask.open}
        canCreate={canCreate}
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
      <Modal
        title={`容器日志 - ${logName}`}
        open={logOpen}
        onCancel={() => setLogOpen(false)}
        footer={null}
        width={920}
        rootClassName="log-viewer-modal"
      >
        <ContainerLogViewer type="container" target={logId} title={logName} />
      </Modal>
      {/* 容器详情抽屉（ISSUE #11：列表点击名称展开） */}
      <ContainerDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
      />
      {/* 导出预览弹窗：内容只读预览 + 一键复制 + 下载（ISSUE #214） */}
      <ContainerExportModal
        name={exportTarget?.name ?? ""}
        detail={exportDetail}
        content={exportContent}
        loading={exportLoading}
        error={exportError}
        onReload={() => exportTarget && reloadExport(exportTarget)}
        onClose={closeExport}
      />
      <ContainerCreateModal
        open={createOpen}
        onCancel={() => setCreateOpen(false)}
        onCreated={(name, taskId) => {
          setCreateOpen(false);
          createTask.open(taskId, `创建容器：${name}`);
        }}
      />
      <ContainerProgress task={createTask.task} onClose={createTask.close} />
      <ContainerProgress task={cleanTask.task} onClose={cleanTask.close} />
      <ContainerProgress task={removeTask.task} onClose={removeTask.close} />
      <ContainerRenameModal
        target={renameTarget}
        onClose={() => setRenameTarget(null)}
        onDone={() => load()}
      />
      <ContainerCommitModal
        target={commitTarget}
        onClose={() => setCommitTarget(null)}
        onDone={() => load()}
      />
    </div>
  );
}
