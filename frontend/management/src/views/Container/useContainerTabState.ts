/**
 * 容器标签页状态中枢：列表加载、筛选、引擎跟随、详情/导出/创建等弹窗状态。
 *
 * 从 ContainersTab 拆出（单文件行数门禁）：状态与数据流集中在这里，
 * ContainersTab 只保留行操作与页面布局，弹窗渲染收敛在 ContainersTabModals。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { message } from "antd";
import { reportError } from "@/utils/error";
import { getDockerContainers } from "@/api/container";
import type {
  DockerContainerItem,
  DockerDegradedEngine,
} from "@/types/container/response";
import type { DockerContainerDetail } from "@/types/container/detail";
import { useContainerStats } from "./useContainerStats";
import { useContainerTerminal } from "./useContainerTerminal";
import { useContainerExport } from "./useContainerExport";
import { useContainerEgress } from "./useContainerEgress";
import { useListPagination } from "./listPagination";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";

/** 「更多」弹窗的目标容器（null 表示弹窗关闭） */
export type ContainerTarget = DockerContainerItem | null;

export function useContainerTabState(defaultEngine = "") {
  const [rows, setRows] = useState<DockerContainerItem[]>([]);
  const openTerminal = useContainerTerminal();
  // 本轮聚合列表里不可达的引擎端点（部分引擎失败不算整体失败，但要让用户看见）
  const [degraded, setDegraded] = useState<DockerDegradedEngine[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [status, setStatus] = useState<string | undefined>();
  const [showAll, setShowAll] = useState(true);
  // 引擎归属筛选：默认跟随当前纳管引擎，留空为「全部引擎」聚合视图
  const [engine, setEngine] = useState<string>(defaultEngine || "");
  const { egressLoadingId, toggleEgress } = useContainerEgress(setRows);
  const [logOpen, setLogOpen] = useState(false);
  const [logId, setLogId] = useState("");
  const [logName, setLogName] = useState("");
  const [selectedIds, setSelectedIds] = useState<React.Key[]>([]);
  const { resetPage, pagination } = useListPagination("个容器");
  const stats = useContainerStats(
    rows.filter((r) => r.state === "running").map((r) => r.id),
  );
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerContainerDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  const exportCtx = useContainerExport();
  // 创建容器：弹窗 → 后台任务（镜像拉取 + 创建 + 启动），进度弹窗轮询
  const [createOpen, setCreateOpen] = useState(false);
  // 「更多」操作：重命名 / 磁盘扩容 / 提交为镜像（弹窗目标容器）
  const [renameTarget, setRenameTarget] = useState<ContainerTarget>(null);
  const [stopTarget, setStopTarget] = useState<ContainerTarget>(null);
  const [runtimeTarget, setRuntimeTarget] = useState<ContainerTarget>(null);
  const [diskTarget, setDiskTarget] = useState<ContainerTarget>(null);
  const [dataDiskTarget, setDataDiskTarget] = useState<ContainerTarget>(null);
  const [resourceTarget, setResourceTarget] = useState<ContainerTarget>(null);
  const [startupTarget, setStartupTarget] = useState<ContainerTarget>(null);
  const [bindTarget, setBindTarget] = useState<ContainerTarget>(null);
  const [templateTarget, setTemplateTarget] = useState<ContainerTarget>(null);
  const [cloneTarget, setCloneTarget] = useState<ContainerTarget>(null);
  const [archiveExportTarget, setArchiveExportTarget] =
    useState<ContainerTarget>(null);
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
  // 当前纳管引擎切换后（含商店纳管等未走引擎 Tab 的路径），列表默认范围
  // 跟随新引擎重置并重新拉取；用户手动改过的筛选在下一次切换前保留。
  const engineSynced = useRef(false);
  useEffect(() => {
    const kind = defaultEngine || "";
    if (!engineSynced.current) {
      engineSynced.current = true;
      return;
    }
    setEngine(kind);
    resetPage();
    load(name, kind);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [defaultEngine]);

  return {
    rows,
    degraded,
    loading,
    name,
    setName,
    status,
    setStatus,
    showAll,
    setShowAll,
    engine,
    setEngine,
    load,
    resetPage,
    pagination,
    stats,
    openTerminal,
    egressLoadingId,
    toggleEgress,
    logOpen,
    setLogOpen,
    logId,
    setLogId,
    logName,
    setLogName,
    selectedIds,
    setSelectedIds,
    detailOpen,
    setDetailOpen,
    detail,
    setDetail,
    detailLoading,
    setDetailLoading,
    createOpen,
    setCreateOpen,
    renameTarget,
    setRenameTarget,
    stopTarget,
    setStopTarget,
    runtimeTarget,
    setRuntimeTarget,
    diskTarget,
    setDiskTarget,
    dataDiskTarget,
    setDataDiskTarget,
    resourceTarget,
    setResourceTarget,
    startupTarget,
    setStartupTarget,
    bindTarget,
    setBindTarget,
    templateTarget,
    setTemplateTarget,
    cloneTarget,
    setCloneTarget,
    archiveExportTarget,
    setArchiveExportTarget,
    commitTarget,
    setCommitTarget,
    createTask,
    cleanTask,
    removeTask,
    ...exportCtx,
  };
}

export type ContainerTabState = ReturnType<typeof useContainerTabState>;
