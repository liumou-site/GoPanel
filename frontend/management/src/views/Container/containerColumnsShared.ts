import type { DockerContainerItem } from "@/types/container/response";
/** 容器列表列共用文案与引擎展示名。 */
/** 长文本省略展示，悬停 Tooltip 查看完整内容 */
export const shortText = (v: string, max = 32) =>
  v.length > max ? `${v.slice(0, max)}…` : v;

/** 镜像名取最后一段（registry/命名空间/仓库:tag → 仓库:tag），列宽按内容自适应 */
export const shortImage = (v?: string) => (v || "").split("/").pop() || "-";

/** 引擎展示名（后端多引擎聚合返回 engine；旧数据按 Docker 兜底） */
export const engineName = (engine?: string) => {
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

/** LXC 启动策略菜单项（自 ContainersColumns.tsx 拆分，避免列定义超行数限制）。 */
export const lxcStartupMenuItem = (
  row: DockerContainerItem,
  onStartup: (row: DockerContainerItem) => void,
) => ({
  key: "startup",
  label: "启动策略",
  onClick: () => onStartup(row),
});

/** LXC 目录绑定菜单项（宿主机目录 → 容器路径，类似 docker -v）。 */
export const lxcBindMenuItem = (
  row: DockerContainerItem,
  onBind: (row: DockerContainerItem) => void,
) => ({
  key: "bind-mounts",
  label: "目录绑定",
  onClick: () => onBind(row),
});

/** LXC 专属操作菜单：磁盘、规格、启动策略、目录绑定、模板/克隆/导出。 */
export function lxcActionMenuItems(
  row: DockerContainerItem,
  actions: {
    onResizeDisk: (row: DockerContainerItem) => void;
    onManageDisks: (row: DockerContainerItem) => void;
    onAdjustResources: (row: DockerContainerItem) => void;
    onStartup: (row: DockerContainerItem) => void;
    onBind: (row: DockerContainerItem) => void;
    onTemplate: (row: DockerContainerItem) => void;
    onClone: (row: DockerContainerItem) => void;
    onExportImage: (row: DockerContainerItem) => void;
  },
) {
  return [
    {
      key: "resize-disk",
      label: "磁盘扩容",
      onClick: () => actions.onResizeDisk(row),
    },
    {
      key: "manage-disks",
      label: "磁盘管理",
      onClick: () => actions.onManageDisks(row),
    },
    {
      key: "resource-spec",
      label: "调整规格",
      onClick: () => actions.onAdjustResources(row),
    },
    lxcStartupMenuItem(row, actions.onStartup),
    lxcBindMenuItem(row, actions.onBind),
    {
      key: "lxc-template",
      label: "制作模板镜像",
      onClick: () => actions.onTemplate(row),
    },
    {
      key: "lxc-clone",
      label: "克隆容器",
      onClick: () => actions.onClone(row),
    },
    {
      key: "lxc-export-image",
      label: "导出镜像",
      onClick: () => actions.onExportImage(row),
    },
  ];
}
