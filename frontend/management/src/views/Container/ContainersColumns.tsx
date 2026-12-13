import type { ColumnsType } from "antd/es/table";
import { Button, Dropdown, Space, Switch, Tag, Tooltip } from "antd";
import { EditOutlined, SaveOutlined } from "@ant-design/icons";
import { DownOutlined, DownloadOutlined } from "@ant-design/icons";
import type {
  DockerContainerItem,
  DockerContainerStat,
} from "@/types/container/response";
import { formatDateTime } from "@/utils/format";
import { stateColor } from "./detailShared";
import NetworkCell from "./NetworkCell";
import ResourceSpecCell from "./ResourceSpecCell";
import {
  engineName,
  lxcActionMenuItems,
  ownerLabel,
  shortImage,
  shortText,
} from "./containerColumnsShared";

/** Docker 容器表格列定义（自 ContainersTab.tsx 拆分） */
export function ContainersColumns(opts: {
  onAction: (id: string, action: string) => void;
  onLogs: (r: DockerContainerItem) => void;
  onTerminal: (r: DockerContainerItem) => void;
  onExport: (r: DockerContainerItem) => void;
  onView: (r: DockerContainerItem) => void;
  onRename: (r: DockerContainerItem) => void;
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
}): ColumnsType<DockerContainerItem> {
  const {
    onAction,
    onLogs,
    onTerminal,
    onExport,
    onView,
    onRename,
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
      width: 110,
      render: (v: string, r) => <Tag color={stateColor(v)}>{r.status}</Tag>,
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
    {
      title: "操作",
      key: "actions",
      width: 170,
      render: (_, r) => {
        const menuItems = [];
        if (r.state !== "running") {
          menuItems.push({
            key: "start",
            label: "启动",
            onClick: () => onAction(r.id, "start"),
          });
        } else {
          menuItems.push({
            key: "stop",
            label: "停止",
            onClick: () => onAction(r.id, "stop"),
          });
        }
        menuItems.push({
          key: "restart",
          label: "重启",
          onClick: () => onAction(r.id, "restart"),
        });
        menuItems.push({ type: "divider" as const });
        menuItems.push({
          key: "rename",
          icon: <EditOutlined />,
          label: "重命名",
          onClick: () => onRename(r),
        });
        if (r.engine === "lxc") {
          menuItems.push(
            ...lxcActionMenuItems(r, {
              onResizeDisk,
              onManageDisks,
              onAdjustResources,
              onStartup,
              onBind,
              onTemplate,
              onClone,
              onExportImage,
            }),
          );
        }
        if (canCommit && r.engine !== "lxc") {
          menuItems.push({
            key: "commit",
            icon: <SaveOutlined />,
            label: "提交为镜像",
            onClick: () => onCommit(r),
          });
        }
        if (canExport) {
          menuItems.push({
            key: "export",
            icon: <DownloadOutlined />,
            label: "导出 YAML",
            onClick: () => onExport(r),
          });
        }
        menuItems.push({ type: "divider" as const });
        menuItems.push({
          key: "remove",
          danger: true,
          label: "删除",
          onClick: () => onRemove(r),
        });
        return (
          <Space>
            {r.state === "running" && (
              <Button size="small" onClick={() => onTerminal(r)}>
                终端
              </Button>
            )}
            {/* LXC 系统容器没有容器级 stdout/stderr 日志（/var/log/lxc 仅有
                lxc 自身启动日志），日志入口对 LXC 不可用，直接不展示 */}
            {r.engine !== "lxc" && (
              <Button size="small" onClick={() => onLogs(r)}>
                日志
              </Button>
            )}
            <Dropdown
              menu={{ items: menuItems }}
              trigger={["click"]}
              getPopupContainer={() => document.body}
            >
              <Button size="small">
                更多 <DownOutlined />
              </Button>
            </Dropdown>
          </Space>
        );
      },
    },
  ];
  return columns;
}
