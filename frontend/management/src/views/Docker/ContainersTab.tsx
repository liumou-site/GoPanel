/** Docker 容器标签页：列表筛选 + 多选批量操作 + 更多下拉 */
import { reportError } from "@/utils/error";
import DockerLogViewer from "./DockerLogViewer";
import { useCallback, useEffect, useState } from "react";
import { Button, Modal, Popconfirm, Space, Table, message } from "antd";
import { ReloadOutlined, StopOutlined } from "@ant-design/icons";
import {
  exportDockerContainer,
  getDockerContainerDetail,
  getDockerContainers,
  type DockerExportResult,
} from "@/api/docker";
import {
  dockerContainerAction,
  removeDockerContainersBatch,
} from "@/api/docker_container";
import type { DockerContainerDetail } from "@/types/docker/detail";
import type { DockerContainerItem } from "@/types/docker/response";
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import ContainersToolbar from "./ContainersToolbar";
import { ContainersColumns } from "./ContainersColumns";
import ContainerExportModal from "./ContainerExportModal";
import ContainerCreateModal from "./ContainerCreateModal";
import {
  ContainerCommitModal,
  ContainerRenameModal,
} from "./ContainerMoreModals";
import TaskProgressModal from "./TaskProgressModal";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import "./docker.css";

export default function ContainersTab() {
  const [rows, setRows] = useState<DockerContainerItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [status, setStatus] = useState<string | undefined>();
  const [showAll, setShowAll] = useState(true);
  const [logOpen, setLogOpen] = useState(false);
  const [logId, setLogId] = useState("");
  const [logName, setLogName] = useState("");
  const [selectedIds, setSelectedIds] = useState<React.Key[]>([]);
  // 受控分页：筛选后行数变少也要保留「每页条数」选择器（anttd 默认在总数
  // 较小时会自动隐藏，曾导致筛选后分页大小设置消失）
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  // 容器详情抽屉（ISSUE #11）：点击名称按需 inspect 单个容器
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerContainerDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);
  // 导出预览（ISSUE #214）：先取回内容在弹窗里展示，复制 / 下载都由弹窗承接
  const [exportTarget, setExportTarget] = useState<DockerContainerItem | null>(
    null,
  );
  const [exportDetail, setExportDetail] = useState<DockerExportResult | null>(
    null,
  );
  const [exportContent, setExportContent] = useState("");
  const [exportLoading, setExportLoading] = useState(false);
  const [exportError, setExportError] = useState("");
  // 创建容器：弹窗 → 后台任务（镜像拉取 + 创建 + 启动），进度弹窗轮询
  const [createOpen, setCreateOpen] = useState(false);
  // 「更多」操作：重命名 / 提交为镜像（弹窗目标容器）
  const [renameTarget, setRenameTarget] = useState<DockerContainerItem | null>(
    null,
  );
  const [commitTarget, setCommitTarget] = useState<DockerContainerItem | null>(
    null,
  );

  const load = useCallback(
    async (n = name) => {
      setLoading(true);
      try {
        // 指定状态筛选时强制包含全部容器，否则已停止容器无法命中
        setRows(
          await getDockerContainers({
            name: n,
            all: status || showAll ? 1 : 0,
            status,
          }),
        );
      } catch (err) {
        message.error(reportError(err, "加载容器失败"));
      } finally {
        setLoading(false);
      }
    },
    [name, status, showAll],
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

  /**
   * 批量删除：创建后台任务（逐条 force 删除），立即返回 task_id。
   * 选中数量多时同步删除必然撞前端超时；任务在后台跑，弹窗可关，
   * 随时到「任务中心」看逐条进度与结果。
   */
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

  /**
   * 拉取单个容器的导出内容（不落盘，交给预览弹窗展示）。
   *
   * 同一次请求同时得到文本与 Blob：文本用于预览 / 复制，Blob 用于弹窗内下载，
   * 避免「预览的内容」与「下载的文件」来自两次后端生成而可能不一致。
   */
  const loadExport = useCallback(async (r: DockerContainerItem) => {
    setExportLoading(true);
    setExportError("");
    try {
      const detail = await exportDockerContainer(r.id);
      setExportDetail(detail);
      setExportContent(await detail.blob.text());
    } catch (err) {
      const reason = reportError(err, "导出容器配置失败");
      setExportDetail(null);
      setExportContent("");
      setExportError(reason);
    } finally {
      setExportLoading(false);
    }
  }, []);

  /** 打开导出预览弹窗并加载内容 */
  const exportOne = (r: DockerContainerItem) => {
    setExportTarget(r);
    setExportDetail(null);
    setExportContent("");
    setExportError("");
    loadExport(r);
  };

  /** 关闭导出预览弹窗并清掉上一次的内容，避免重开时闪旧数据 */
  const closeExport = () => {
    setExportTarget(null);
    setExportDetail(null);
    setExportContent("");
    setExportError("");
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

  const columns = ContainersColumns({
    onAction: act,
    onLogs: showLogs,
    onExport: exportOne,
    onView: showDetail,
    onRename: setRenameTarget,
    onCommit: setCommitTarget,
  });
  return (
    <div>
      <ContainersToolbar
        name={name}
        onNameChange={setName}
        status={status}
        onStatusChange={(v) => {
          setStatus(v);
          setPage(1);
        }}
        onSearch={() => {
          setPage(1);
          load();
        }}
        onRefresh={() => load()}
        showAll={showAll}
        onToggleAll={() => setShowAll(!showAll)}
        onCreate={() => setCreateOpen(true)}
        onCleanTask={cleanTask.open}
      />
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
        pagination={{
          current: Math.min(page, Math.max(1, Math.ceil(rows.length / pageSize))),
          pageSize,
          showSizeChanger: true,
          pageSizeOptions: [10, 20, 50, 100],
          showTotal: (t) => `共 ${t} 个容器`,
          onChange: (p, s) => {
            setPage(p);
            setPageSize(s);
          },
        }}
      />
      {/* 批量操作栏 */}
      {selectedIds.length > 0 && (
        <div className="docker-batch-bar">
          <Space>
            <span>已选 {selectedIds.length} 项</span>
            <Button size="small" onClick={() => batchAct("start")}>
              启动
            </Button>
            <Button size="small" onClick={() => batchAct("stop")}>
              停止
            </Button>
            <Button
              size="small"
              icon={<ReloadOutlined />}
              onClick={() => batchAct("restart")}
            >
              重启
            </Button>
            <Popconfirm
              title={`确认删除选中的 ${selectedIds.length} 个容器？`}
              description="将创建后台删除任务，可在任务中心查看进度"
              onConfirm={batchRemove}
            >
              <Button size="small" danger icon={<StopOutlined />}>
                批量删除
              </Button>
            </Popconfirm>
            <Button size="small" onClick={() => setSelectedIds([])}>
              取消选择
            </Button>
          </Space>
        </div>
      )}
      <Modal
        title={`容器日志 - ${logName}`}
        open={logOpen}
        onCancel={() => setLogOpen(false)}
        footer={null}
        width={920}
      >
        <DockerLogViewer type="container" target={logId} title={logName} />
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
        onReload={() => exportTarget && loadExport(exportTarget)}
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
      <TaskProgressModal
        taskId={createTask.task?.taskId ?? null}
        title={createTask.task?.title ?? ""}
        onClose={createTask.close}
      />
      <TaskProgressModal
        taskId={cleanTask.task?.taskId ?? null}
        title={cleanTask.task?.title ?? ""}
        onClose={cleanTask.close}
      />
      <TaskProgressModal
        taskId={removeTask.task?.taskId ?? null}
        title={removeTask.task?.title ?? ""}
        onClose={removeTask.close}
      />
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
