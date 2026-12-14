/** 容器列表操作列：生命周期动作、终端、日志、LXC 专属动作与删除 */
import { Button, Dropdown, Space } from "antd";
import {
  DownOutlined,
  DownloadOutlined,
  EditOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import type { ColumnsType } from "antd/es/table";
import type { DockerContainerItem } from "@/types/container/response";
import type { ContainerEngineCapabilities } from "@/types/container/capabilities";
import { lxcActionMenuItems } from "./containerColumnsShared";

export interface ContainerActionsOptions {
  onAction: (id: string, action: string) => void;
  onLogs: (r: DockerContainerItem) => void;
  onTerminal: (r: DockerContainerItem) => void;
  onExport: (r: DockerContainerItem) => void;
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
  canCommit?: boolean;
  canExport?: boolean;
  capabilities?: ContainerEngineCapabilities | null;
}

export function containerActionsColumn(
  opts: ContainerActionsOptions,
): ColumnsType<DockerContainerItem>[number] {
  const {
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
    canCommit = true,
    canExport = true,
    capabilities,
  } = opts;

  return {
    title: "操作",
    key: "actions",
    width: 170,
    render: (_, r) => {
      const canFeature = (key: string, fallback = true) => {
        if (!capabilities || capabilities.kind !== r.engine) return fallback;
        return capabilities.features[key]?.enabled !== false;
      };
      const menuItems = [];
      if (r.state === "running") {
        menuItems.push({
          key: "stop",
          label: "停止",
          onClick: () => onAction(r.id, "stop"),
        });
        menuItems.push({
          key: "stop-graceful",
          label: "优雅停止…",
          onClick: () => onStop(r),
        });
        if (canFeature("container.pause", r.engine !== "nerdctl")) {
          menuItems.push({
            key: "pause",
            label: "暂停",
            onClick: () => onAction(r.id, "pause"),
          });
        }
        if (canFeature("container.kill")) {
          menuItems.push({
            key: "kill",
            label: "强制终止",
            onClick: () => onAction(r.id, "kill"),
          });
        }
      } else if (r.state === "paused") {
        menuItems.push({
          key: "unpause",
          label: "继续运行",
          onClick: () => onAction(r.id, "unpause"),
        });
        menuItems.push({
          key: "stop-paused",
          label: "停止",
          onClick: () => onAction(r.id, "stop"),
        });
      } else {
        menuItems.push({
          key: "start",
          label: "启动",
          onClick: () => onAction(r.id, "start"),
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
      if (r.engine !== "lxc" && canFeature("container.update")) {
        menuItems.push({
          key: "runtime",
          label: "调整运行规格…",
          onClick: () => onUpdateRuntime(r),
        });
      }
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
          {/* LXC 系统容器没有容器级 stdout/stderr 日志 */}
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
  };
}
