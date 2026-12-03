/** Docker 容器标签页 — 筛选栏 + 导出操作 */
import { useState } from "react";
import { Button, Input, Modal, Select, Space, message } from "antd";
import {
  DownloadOutlined,
  FileZipOutlined,
  PlusCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { reportError } from "@/utils/error";
import { downloadBlob } from "@/utils/format";
import { exportAllDockerContainers } from "@/api/container";
import CleanInfraModal from "./CleanInfraModals";
import { useEngineFilterOptions } from "./engineFilterOptions";

/** 容器状态选项（docker state 语义） */
const CONTAINER_STATES = [
  { value: "running", label: "运行中" },
  { value: "paused", label: "已暂停" },
  { value: "exited", label: "已退出" },
  { value: "created", label: "已创建" },
  { value: "dead", label: "已死亡" },
];

interface Props {
  name: string; /** 容器名称筛选关键字（必填） */
  onNameChange: (value: string) => void; /** 名称筛选变更回调（必填） */
  status?: string; /** 容器状态筛选（可选） */
  onStatusChange: (
    value: string | undefined,
  ) => void; /** 状态筛选变更回调（必填） */
  engine?: string; /** 引擎归属筛选（留空为全部，可选） */
  onEngineChange: (value: string) => void; /** 引擎筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
  showAll: boolean; /** 是否显示全部容器（必填） */
  onToggleAll: () => void; /** 切换显示全部/仅运行中回调（必填） */
  onCreate: () => void; /** 打开创建容器弹窗回调（必填） */
  onCleanTask: (
    taskId: string,
    title: string,
  ) => void; /** 容器清理任务创建回调（必填） */
  canCreate?: boolean; /** 当前引擎是否支持创建容器（LXC 为 false） */
  canExport?: boolean; /** 当前引擎是否支持导出（LXC 为 false） */
  canClean?: boolean; /** 当前引擎是否支持批量清理（LXC 为 false） */
}

/** 生成带时间戳的导出文件名 */
function stampName(prefix: string, ext: string) {
  const now = new Date();
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${prefix}-${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}.${ext}`;
}

export default function ContainersToolbar({
  name,
  onNameChange,
  status,
  onStatusChange,
  engine,
  onEngineChange,
  onSearch,
  onRefresh,
  showAll,
  onToggleAll,
  onCreate,
  onCleanTask,
  canCreate = true,
  canExport = true,
  canClean = true,
}: Props) {
  const [exportOpen, setExportOpen] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [cleanOpen, setCleanOpen] = useState(false);
  const engineOptions = useEngineFilterOptions(true);

  const handleExportAll = async () => {
    setExporting(true);
    try {
      const blob = await exportAllDockerContainers();
      downloadBlob(blob, stampName("gopanel-containers", "zip"));
      message.success("全量导出完成");
      setExportOpen(false);
    } catch (err) {
      message.error(reportError(err, "全量导出失败"));
    } finally {
      setExporting(false);
    }
  };

  return (
    <Space className="docker-filter-bar" wrap>
      <Input
        prefix={<SearchOutlined />}
        placeholder="按容器名称筛选"
        value={name}
        onChange={(e) => onNameChange(e.target.value)}
        onPressEnter={onSearch}
        style={{ width: 220 }}
      />
      <Select
        placeholder="容器状态"
        value={status}
        onChange={onStatusChange}
        style={{ width: 120 }}
        allowClear
        options={CONTAINER_STATES}
      />
      <Select
        value={engine || ""}
        onChange={onEngineChange}
        style={{ width: 140 }}
        options={engineOptions}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button onClick={onToggleAll}>
        {showAll ? "仅显示运行中" : "显示全部"}
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
      {canCreate ? (
        <Button type="primary" icon={<PlusCircleOutlined />} onClick={onCreate}>
          创建容器
        </Button>
      ) : null}
      {canClean ? (
        <Button
          danger
          onClick={() => setCleanOpen(true)}
          title="批量清理非运行状态的容器"
        >
          清理容器
        </Button>
      ) : null}
      {canExport ? (
        <Button
          icon={<FileZipOutlined />}
          onClick={() => setExportOpen(true)}
          title="导出全部容器配置为 ZIP（编排项目导出完整原始 yml）"
        >
          全量导出
        </Button>
      ) : null}
      <Modal
        open={exportOpen}
        title="全量导出容器配置"
        okText="导出"
        cancelText="取消"
        confirmLoading={exporting}
        onOk={handleExportAll}
        onCancel={() => setExportOpen(false)}
      >
        <p style={{ marginBottom: 12, color: "var(--text-2)" }}>
          导出全部容器为 ZIP 压缩包。由 compose 编排创建的容器会按项目导出
          **完整原始 yml**（含项目内全部服务与 .env，同项目只出现一次），
          其余容器逐份反推 compose YAML；包内附 README
          清单说明需人工确认的挂载与网络。
        </p>
      </Modal>
      {canExport ? (
        <span className="docker-export-hint">
          <DownloadOutlined /> 表格行内「导出 YAML」先预览内容，可一键复制或下载
        </span>
      ) : null}
      <CleanInfraModal
        open={cleanOpen}
        kind="container"
        onCancel={() => setCleanOpen(false)}
        onTaskCreated={onCleanTask}
      />
    </Space>
  );
}
