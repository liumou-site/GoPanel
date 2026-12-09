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

/** 长文本省略展示，悬停 Tooltip 查看完整内容 */
const shortText = (v: string, max = 32) =>
  v.length > max ? `${v.slice(0, max)}…` : v;

/** 镜像名取最后一段（registry/命名空间/仓库:tag → 仓库:tag），列宽按内容自适应 */
const shortImage = (v?: string) => (v || "").split("/").pop() || "-";

/** 引擎展示名（后端多引擎聚合返回 engine；旧数据按 Docker 兜底） */
const engineName = (engine?: string) => {
  if (engine === "kiri") return "Kiri";
  if (engine === "podman") return "Podman";
  if (engine === "nerdctl") return "nerdctl";
  if (engine === "lxc") return "LXC";
  return "Docker";
};

/** 容器归属：引擎类型 + 非 root 的所属用户 */
export const ownerLabel = (engine?: string, owner?: string) => {
  if (engine === "kiri" && (!owner || owner === "root")) {
    return "Kiri（系统共享）";
  }
  const base = engineName(engine);
  return owner && owner !== "root" ? `${base} · ${owner}` : base;
};

/** Docker 容器表格列定义（自 ContainersTab.tsx 拆分） */
export function ContainersColumns(opts: {
  onAction: (id: string, action: string) => void;
  onLogs: (r: DockerContainerItem) => void;
  onTerminal: (r: DockerContainerItem) => void;
  onExport: (r: DockerContainerItem) => void;
  onView: (r: DockerContainerItem) => void;
  onRename: (r: DockerContainerItem) => void;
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
      title: "名称",
      dataIndex: "name",
      key: "name",
      width: 160,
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
      width: 170,
      render: (v: string) => <Tooltip title={v}>{shortImage(v)}</Tooltip>,
    },
    {
      title: "归属",
      key: "owner",
      width: 110,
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
      render: (v: string, r) => <Tag color={stateColor(v)}>{r.status}</Tag>,
    },
    {
      title: "端口",
      dataIndex: "ports",
      key: "ports",
      width: 140,
      render: (v?: string[]) => {
        if (!v || v.length === 0) return "-";
        const all = v.join(", ");
        const shown =
          v.length > 3 ? `${v.slice(0, 3).join(", ")} +${v.length - 3}` : all;
        return <Tooltip title={all}>{shown}</Tooltip>;
      },
    },
    {
      title: "网络流量",
      key: "network",
      width: 210,
      render: (_, r) => <NetworkCell stat={stats[r.id]} />,
    },
    {
      title: <Tooltip title="仅阻断容器主动发起的新连接">出站访问</Tooltip>,
      key: "egress",
      width: 100,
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
      width: 170,
      render: (v: number) => formatDateTime(v * 1000),
    },
    {
      title: "操作",
      key: "actions",
      width: 200,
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
        if (canCommit) {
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
