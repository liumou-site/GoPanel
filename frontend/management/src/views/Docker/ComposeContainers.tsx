/**
 * 编排项目容器表格：名称 / 状态 / 资源使用率 / 快捷操作（终端、日志）
 */
import { useCallback, useEffect, useState } from "react";
import { Button, Modal, Space, Table, Tag, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  CodeOutlined,
  FileTextOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import {
  createDockerTerminalTicket,
  getDockerContainerLogs,
  getDockerContainerStats,
} from "@/api/docker";
import {
  getDockerComposeContainers,
  type DockerComposeContainer,
} from "@/api/docker_compose";
import type { DockerContainerStat } from "@/types/docker/response";
import { reportError } from "@/utils/error";

const stateColor = (state: string) =>
  state === "running" ? "green" : state === "exited" ? "default" : "orange";

/** 渲染资源使用率（保留两位小数） */
function usageCell(stat?: DockerContainerStat) {
  if (!stat)
    return <span style={{ color: "var(--motrix-text-muted)" }}>-</span>;
  return (
    <div style={{ fontSize: 12, lineHeight: 1.6 }}>
      <div>CPU: {stat.cpu.toFixed(2)}%</div>
      <div>内存: {stat.mem.toFixed(2)}%</div>
    </div>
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
  const [logText, setLogText] = useState("");
  const [logName, setLogName] = useState("");
  const [connecting, setConnecting] = useState("");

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

  /** 容器日志（弹窗查看） */
  const showLogs = async (r: DockerComposeContainer) => {
    setLogName(r.name);
    setLogOpen(true);
    setLogText("");
    try {
      const res = await getDockerContainerLogs(r.id || r.name, 300);
      setLogText(res.logs || "");
    } catch (e) {
      message.error(reportError(e, "读取日志失败"));
    }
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

  const columns: ColumnsType<DockerComposeContainer> = [
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      render: (v: string, r) => (
        <div>
          <div>{v}</div>
          {r.service && (
            <div style={{ fontSize: 12, color: "var(--motrix-text-muted)" }}>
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
      render: (_, r) => usageCell(stats[r.id]),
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
        width={860}
      >
        <pre className="docker-log-viewer">{logText}</pre>
      </Modal>
    </div>
  );
}
