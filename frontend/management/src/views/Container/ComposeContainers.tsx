/**
 * 编排项目容器表格：名称 / 状态 / 资源使用率（悬浮展示完整资源详情）/ 快捷操作（终端、日志）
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
  getDockerContainerStats,
} from "@/api/container";
import {
  getDockerComposeContainers,
  type DockerComposeContainer,
  type DockerComposePortLink,
} from "@/api/container_compose";
import type { DockerContainerStat } from "@/types/container/response";
import { reportError } from "@/utils/error";
import ContainerLogViewer from "./ContainerLogViewer";
import ContainerDetailDrawer from "./ContainerDetailDrawer";
import ComposeAccessLinks from "./ComposeAccessLinks";
import { stateColor } from "./detailShared";
import type { DockerContainerDetail } from "@/types/container/detail";
import { getDockerContainerDetail } from "@/api/container";
import UsageCell from "./UsageCell";

interface Props {
  project: string; /** 编排项目名称（必填） */
  /** 宿主机映射端口（访问地址条：与「刷新」同排，不再单独占一行） */
  ports?: DockerComposePortLink[];
  /** 系统设置中的访问地址（空则回退当前页面主机） */
  accessAddress?: string;
  /** 反向代理域名地址（商店应用后端节点被站点绑定时给出） */
  proxyUrls?: string[];
}

export default function ComposeContainers({
  project,
  ports = [],
  accessAddress = "",
  proxyUrls = [],
}: Props) {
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
      <div
        style={{
          display: "flex",
          alignItems: "center",
          gap: 8,
          marginBottom: 8,
        }}
      >
        <div style={{ flex: 1, minWidth: 0 }}>
          <ComposeAccessLinks
            ports={ports}
            accessAddress={accessAddress}
            proxyUrls={proxyUrls}
          />
        </div>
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
        <ContainerLogViewer type="container" target={logId} title={logName} />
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
