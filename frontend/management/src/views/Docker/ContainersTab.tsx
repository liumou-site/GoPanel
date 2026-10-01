/** Docker 容器标签页：列表筛选 + 多选批量操作 + 更多下拉 */
import { reportError } from "@/utils/error";
import { useCallback, useEffect, useState } from "react";
import { Button, Modal, Popconfirm, Space, Table, message } from "antd";
import { ReloadOutlined, StopOutlined } from "@ant-design/icons";
import {
  dockerContainerAction,
  exportDockerContainer,
  getDockerContainerLogs,
  getDockerContainers,
  type DockerExportResult,
} from "@/api/docker";
import type { DockerContainerItem } from "@/types/docker/response";
import ContainersToolbar from "./ContainersToolbar";
import { ContainersColumns } from "./ContainersColumns";
import ContainerExportModal from "./ContainerExportModal";
import "./docker.css";

export default function ContainersTab() {
  const [rows, setRows] = useState<DockerContainerItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [name, setName] = useState("");
  const [status, setStatus] = useState<string | undefined>();
  const [showAll, setShowAll] = useState(true);
  const [logOpen, setLogOpen] = useState(false);
  const [logText, setLogText] = useState("");
  const [logName, setLogName] = useState("");
  const [selectedIds, setSelectedIds] = useState<React.Key[]>([]);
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

  const showLogs = async (r: DockerContainerItem) => {
    setLogName(r.name);
    setLogOpen(true);
    try {
      const res = await getDockerContainerLogs(r.id, 300);
      setLogText(res.logs || "");
    } catch (err) {
      message.error(reportError(err, "读取日志失败"));
    }
  };

  const columns = ContainersColumns({
    onAction: act,
    onLogs: showLogs,
    onExport: exportOne,
  });
  return (
    <div>
      <ContainersToolbar
        name={name}
        onNameChange={setName}
        status={status}
        onStatusChange={setStatus}
        onSearch={() => load()}
        onRefresh={() => load()}
        showAll={showAll}
        onToggleAll={() => setShowAll(!showAll)}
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
              onConfirm={() => batchAct("remove")}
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
        width={860}
      >
        <pre className="docker-log-viewer">{logText}</pre>
      </Modal>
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
    </div>
  );
}
