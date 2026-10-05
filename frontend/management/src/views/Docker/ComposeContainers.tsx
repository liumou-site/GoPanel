/**
 * 编排项目容器表格：名称 / 状态 / 资源使用率（悬浮展示完整资源详情）/ 快捷操作（终端、日志）
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Modal, Space, Table, Tag, Tooltip, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  CodeOutlined,
  FileTextOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  createDockerTerminalTicket,
  getDockerContainerSize,
  getDockerContainerStats,
} from "@/api/docker";
import {
  getDockerComposeContainers,
  type DockerComposeContainer,
} from "@/api/docker_compose";
import type {
  DockerContainerSize,
  DockerContainerStat,
} from "@/types/docker/response";
import { reportError } from "@/utils/error";
import DockerLogViewer from "./DockerLogViewer";
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import { formatBytes, stateColor } from "./detailShared";
import type { DockerContainerDetail } from "@/types/docker/detail";
import { getDockerContainerDetail } from "@/api/docker";

/** CPU 累计时间人性化（入参纳秒）：125 µs / 8.03 s / 3 min 5 s */
function fmtCpuNS(ns: number): string {
  if (ns <= 0) return "0";
  if (ns < 1e3) return `${ns} ns`;
  if (ns < 1e6) return `${(ns / 1e3).toFixed(ns < 1e5 ? 2 : 0)} µs`;
  if (ns < 1e9) return `${(ns / 1e6).toFixed(ns < 1e8 ? 2 : 0)} ms`;
  const s = ns / 1e9;
  if (s < 60) return `${s.toFixed(2)} s`;
  if (s < 3600) return `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;
  return `${(s / 3600).toFixed(2)} h`;
}

/** 资源使用率悬浮详情：CPU / 内存六格明细 + 按需获取容器大小（对齐 1Panel） */
function UsageDetail({ stat }: { stat: DockerContainerStat }) {
  const [size, setSize] = useState<DockerContainerSize | null>(null);
  const [sizeLoading, setSizeLoading] = useState(false);
  const fetchSize = async () => {
    setSizeLoading(true);
    try {
      setSize(await getDockerContainerSize(stat.id));
    } catch (e) {
      message.error(reportError(e, "获取容器大小失败"));
    } finally {
      setSizeLoading(false);
    }
  };
  const cells: { label: string; value: string }[] = [
    { label: "CPU 使用", value: fmtCpuNS(stat.cpu_total_usage) },
    { label: "CPU 总计", value: fmtCpuNS(stat.system_cpu) },
    { label: "核心数", value: String(stat.cores) },
    { label: "内存使用", value: formatBytes(stat.mem_usage) },
    { label: "缓存使用", value: formatBytes(stat.mem_cache) },
    { label: "内存限额", value: formatBytes(stat.mem_limit) },
  ];
  return (
    <div>
      <div className="container-usage-grid">
        {cells.map((c) => (
          <div key={c.label} className="container-usage-cell">
            <div className="container-usage-label">{c.label}</div>
            <div className="container-usage-value">{c.value}</div>
          </div>
        ))}
      </div>
      <div style={{ marginTop: 8, fontSize: 12 }}>
        {size ? (
          <span>
            可写层 {formatBytes(size.size_rw)} ／ 总计{" "}
            {formatBytes(size.size_rootfs)}
          </span>
        ) : (
          <Button
            type="link"
            size="small"
            style={{ padding: 0 }}
            loading={sizeLoading}
            onClick={fetchSize}
          >
            获取容器大小
          </Button>
        )}
      </div>
    </div>
  );
}

/** 资源使用率单元格：两行百分比，悬浮弹出完整资源详情 */
function UsageCell({ stat }: { stat?: DockerContainerStat }) {
  if (!stat) return <span style={{ color: "var(--text-2)" }}>-</span>;
  return (
    <Tooltip
      title={<UsageDetail stat={stat} />}
      overlayStyle={{ maxWidth: 460 }}
      overlayInnerStyle={{ padding: 12 }}
      mouseEnterDelay={0.15}
    >
      <div style={{ fontSize: 12, lineHeight: 1.6, cursor: "default" }}>
        <div>CPU: {stat.cpu.toFixed(2)}%</div>
        <div>内存: {stat.mem.toFixed(2)}%</div>
      </div>
    </Tooltip>
  );
}

interface Props {
  project: string; /** 编排项目名称（必填） */
}

export default function ComposeContainers({ project }: Props) {
  const [rows, setRows] = useState<DockerComposeContainer[]>([]);
  const [stats, setStats] = useState<Record<string, DockerContainerStat>>({});
  const [loading, setLoading] = useState(false);
  const [logOpen, setLogOpen] = useState(false);
  const [logId, setLogId] = useState("");
  const [logName, setLogName] = useState("");
  const [connecting, setConnecting] = useState("");
  // 容器详情抽屉（ISSUE #11）：编排容器列表点击名称同样可查详情
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<DockerContainerDetail | null>(null);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(async () => {
    if (!project) return;
    setLoading(true);
    try {
      const cs = await getDockerComposeContainers(project);
      setRows(cs ?? []);
      const ids = (cs ?? []).map((c) => c.id || c.name);
      if (ids.length > 0) {
        try {
          const list = await getDockerContainerStats(ids);
          setStats(Object.fromEntries(list.map((s) => [s.id, s])));
        } catch {
          // 统计失败不阻塞容器列表
        }
      } else {
        setStats({});
      }
    } catch (e) {
      reportError(e, "加载编排容器");
      setRows([]);
    } finally {
      setLoading(false);
    }
  }, [project]);

  useEffect(() => {
    setRows([]);
    setStats({});
    load();
  }, [load]);

  /** 容器日志（弹窗实时流查看） */
  const showLogs = (r: DockerComposeContainer) => {
    setLogName(r.name);
    setLogId(r.id || r.name);
    setLogOpen(true);
  };

  /** 容器终端（新标签页全屏） */
  const openTerminal = async (r: DockerComposeContainer) => {
    setConnecting(r.id);
    try {
      const ticket = await createDockerTerminalTicket(r.id || r.name);
      const base = import.meta.env.BASE_URL || "/";
      const url = `${location.origin}${base}#/docker/terminal/${encodeURIComponent(ticket.name)}?ticket=${encodeURIComponent(ticket.ticket)}&name=${encodeURIComponent(ticket.name)}`;
      window.open(url, "_blank", "noopener");
    } catch (e) {
      message.error(reportError(e, "发起终端连接失败"));
    } finally {
      setConnecting("");
    }
  };

  /** 打开容器详情抽屉（失败时关闭并提示原因） */
  const showDetail = async (r: DockerComposeContainer) => {
    setDetailOpen(true);
    setDetail(null);
    setDetailLoading(true);
    try {
      setDetail(await getDockerContainerDetail(r.id || r.name));
    } catch (e) {
      message.error(reportError(e, "加载容器详情失败"));
      setDetailOpen(false);
    } finally {
      setDetailLoading(false);
    }
  };

  const columns: ColumnsType<DockerComposeContainer> = [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      // 名称改为可点链接：点击直接打开容器详情（ISSUE #11）
      render: (v: string, r) => (
        <div>
          <Button type="link" size="small" onClick={() => showDetail(r)}>
            {v}
          </Button>
          {r.service && (
            <div style={{ fontSize: 12, color: "var(--text-2)" }}>
              服务：{r.service}
            </div>
          )}
        </div>
      ),
    },
    {
      title: "状态",
      dataIndex: "state",
      key: "state",
      width: 110,
      render: (v: string) => (
        <Tag color={stateColor(v)}>{v === "running" ? "已启动" : "已停止"}</Tag>
      ),
    },
    {
      title: "资源使用率",
      key: "usage",
      width: 160,
      render: (_, r) => <UsageCell stat={stats[r.id]} />,
    },
    {
      title: "操作",
      key: "actions",
      width: 140,
      render: (_, r) => (
        <Space>
          <Button
            size="small"
            icon={<CodeOutlined />}
            loading={connecting === r.id}
            disabled={r.state !== "running"}
            onClick={() => openTerminal(r)}
          >
            终端
          </Button>
          <Button
            size="small"
            icon={<FileTextOutlined />}
            onClick={() => showLogs(r)}
          >
            日志
          </Button>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <div style={{ marginBottom: 8, textAlign: "right" }}>
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={loading}
          onClick={load}
        >
          刷新
        </Button>
      </div>
      <Table<DockerComposeContainer>
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={rows}
        columns={columns}
        pagination={false}
        locale={{ emptyText: "该编排项目暂无容器" }}
      />
      <Modal
        title={`容器日志 - ${logName}`}
        open={logOpen}
        onCancel={() => setLogOpen(false)}
        footer={null}
        width={920}
      >
        <DockerLogViewer type="container" target={logId} title={logName} />
      </Modal>
      {/* 容器详情抽屉（ISSUE #11：编排容器点击名称展开） */}
      <ContainerDetailDrawer
        open={detailOpen}
        detail={detail}
        loading={detailLoading}
        onClose={() => setDetailOpen(false)}
      />
    </div>
  );
}
