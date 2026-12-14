import type { ColumnsType } from "antd/es/table";
import { Button, Space, Switch, Tag, Tooltip } from "antd";
import type {
  DockerContainerItem,
  DockerContainerStat,
} from "@/types/container/response";
import type { ContainerEngineCapabilities } from "@/types/container/capabilities";
import { formatDateTime } from "@/utils/format";
import { stateColor } from "./detailShared";
import NetworkCell from "./NetworkCell";
import ResourceSpecCell from "./ResourceSpecCell";
import {
  engineName,
  ownerLabel,
  shortImage,
  shortText,
} from "./containerColumnsShared";
import { containerActionsColumn } from "./ContainerActionsColumn";

/** Docker 容器表格列定义（自 ContainersTab.tsx 拆分） */
export function ContainersColumns(opts: {
  onAction: (id: string, action: string) => void;
  onLogs: (r: DockerContainerItem) => void;
  onTerminal: (r: DockerContainerItem) => void;
  onExport: (r: DockerContainerItem) => void;
  onView: (r: DockerContainerItem) => void;
  onRename: (r: DockerContainerItem) => void;
  onStop: (r: DockerContainerItem) => void;
  onUpdateRuntime: (r: DockerContainerItem) => void;
  onResizeDisk: (r: DockerContainerItem) => void;
  onManageDisks: (r: DockerContainerItem) => void;
  onAdjustResources: (r: DockerContainerItem) => void;
  onStartup: (r: DockerContainerItem) => void;
  onBind: (r: DockerContainerItem) => void;
  onTemplate: (r: DockerContainerItem) => void;
  onClone: (r: DockerContainerItem) => void;
  onExportImage: (r: DockerContainerItem) => void;
  onCommit: (r: DockerContainerItem) => void;
  onRemove: (r: DockerContainerItem) => void;
  onEgressChange: (r: DockerContainerItem, enabled: boolean) => void;
  egressLoadingId?: string;
  stats?: Record<string, DockerContainerStat>;
  canCommit?: boolean;
  canExport?: boolean;
  capabilities?: ContainerEngineCapabilities | null;
}): ColumnsType<DockerContainerItem> {
  const {
    onAction,
    onLogs,
    onTerminal,
    onExport,
    onView,
    onRename,
    onStop,
    onUpdateRuntime,
    onResizeDisk,
    onManageDisks,
    onAdjustResources,
    onStartup,
    onBind,
    onTemplate,
    onClone,
    onExportImage,
    onCommit,
    onRemove,
    onEgressChange,
    egressLoadingId,
    stats = {},
    canCommit = true,
    canExport = true,
    capabilities,
  } = opts;
  const columns: ColumnsType<DockerContainerItem> = [
    {
      title: "ID",
      key: "container_id",
      width: 60,
      sorter: (a, b) => (a.container_id ?? 0) - (b.container_id ?? 0),
      render: (_, r) =>
        r.container_id ? (
          `#${r.container_id}`
        ) : (
          <Tooltip title="Docker 引擎不分配面板数字 ID">-</Tooltip>
        ),
    },
    {
      title: "名称",
      dataIndex: "name",
      key: "name",
      width: 150,
      // 名称改为可点链接：点击直接打开容器详情（ISSUE #11）
      render: (v: string, r) => (
        <Tooltip title="点击查看容器详情">
          <Button type="link" size="small" onClick={() => onView(r)}>
            {shortText(v)}
          </Button>
        </Tooltip>
      ),
    },
    {
      title: "镜像",
      dataIndex: "image",
      key: "image",
      width: 120,
      render: (v: string) => <Tooltip title={v}>{shortImage(v)}</Tooltip>,
    },
    {
      title: "归属",
      key: "owner",
      width: 100,
      render: (_, r) => (
        <Tooltip
          title={
            r.engine === "kiri"
              ? `Kiri 系统 daemon 由 root 运行，容器进程归属 root；按普通用户隔离请使用用户级 Kiri（需在主机的该用户下安装并授权）或 rootless Podman。${r.owner ? `当前归属：${r.owner}` : ""}`
              : r.owner
                ? `${engineName(r.engine)}（${r.owner}）`
                : engineName(r.engine)
          }
        >
          <Tag
            color={
              r.engine === "podman"
                ? "purple"
                : r.engine === "kiri"
                  ? "blue"
                  : r.engine === "lxc"
                    ? "orange"
                    : "default"
            }
          >
            {ownerLabel(r.engine, r.owner)}
          </Tag>
        </Tooltip>
      ),
    },
    {
      title: "状态",
      dataIndex: "state",
      key: "state",
      width: 150,
      render: (v: string, r) => (
        <Space size={4} wrap>
          <Tag color={stateColor(v)}>{r.status}</Tag>
          {r.health_status ? (
            <Tag
              color={
                r.health_status === "healthy"
                  ? "green"
                  : r.health_status === "starting"
                    ? "gold"
                    : "red"
              }
            >
              {r.health_status}
            </Tag>
          ) : null}
        </Space>
      ),
    },
    {
      title: "端口",
      dataIndex: "ports",
      key: "ports",
      width: 90,
      render: (v?: string[]) => {
        if (!v || v.length === 0) return "-";
        const all = v.join(", ");
        const shown =
          v.length > 3 ? `${v.slice(0, 3).join(", ")} +${v.length - 3}` : all;
        return <Tooltip title={all}>{shown}</Tooltip>;
      },
    },
    {
      title: (
        <Tooltip title="CPU cpuset 核数 / 内存上限 / swap 上限与实时使用率">
          资源（规格 / 使用率）
        </Tooltip>
      ),
      key: "resource_spec",
      width: 190,
      render: (_, r) => <ResourceSpecCell row={r} stat={stats[r.id]} />,
    },
    {
      title: "网络流量",
      key: "network",
      width: 180,
      render: (_, r) => <NetworkCell stat={stats[r.id]} />,
    },
    {
      title: <Tooltip title="仅阻断容器主动发起的新连接">出站访问</Tooltip>,
      key: "egress",
      width: 90,
      render: (_, r) => {
        return (
          <Tooltip
            title={`${engineName(r.engine)}：关闭后恢复容器主动访问外部；开启后仅保留外部访问容器的入站连接`}
          >
            <Switch
              size="small"
              checked={!!r.egress_blocked}
              loading={egressLoadingId === r.id}
              disabled={egressLoadingId === r.id}
              checkedChildren="禁止"
              unCheckedChildren="允许"
              onChange={(checked) => onEgressChange(r, checked)}
            />
          </Tooltip>
        );
      },
    },
    {
      title: "创建时间",
      dataIndex: "created",
      key: "created",
      width: 150,
      render: (v: number) => formatDateTime(v * 1000),
    },
    containerActionsColumn({
      onAction,
      onLogs,
      onTerminal,
      onExport,
      onRename,
      onStop,
      onUpdateRuntime,
      onResizeDisk,
      onManageDisks,
      onAdjustResources,
      onStartup,
      onBind,
      onTemplate,
      onClone,
      onExportImage,
      onCommit,
      onRemove,
      canCommit,
      canExport,
      capabilities,
    }),
  ];
  return columns;
}
