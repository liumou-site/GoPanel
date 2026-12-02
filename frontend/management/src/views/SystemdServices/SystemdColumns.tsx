/** systemd 服务列表列定义：状态、unit 名、描述、自启与操作菜单 */

import { Button, Dropdown, Space, Tag, Tooltip } from "antd";
import type { MenuProps } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { SystemdAction, SystemdUnit } from "@/types/systemd/response";
import { appModal } from "@/utils/themeModal";
import { systemdEnabledMeta, SystemdStateTag } from "./SystemdStateTag";

interface ColumnOptions {
  busyUnit: string;
  onDetail: (name: string) => void;
  onAction: (name: string, action: SystemdAction, label: string) => void;
}

/** 需要二次确认的操作（启停 / 重启会中断业务） */
const NEED_CONFIRM = new Set<SystemdAction>(["stop", "restart", "disable"]);

/** 菜单 key → 中文操作名 */
const ACTION_LABELS: Record<SystemdAction, string> = {
  start: "启动",
  stop: "停止",
  restart: "重启",
  reload: "重载配置",
  enable: "开启开机自启",
  disable: "关闭开机自启",
};

/** 生成操作菜单 */
function actionItems(unit: SystemdUnit): MenuProps["items"] {
  const active =
    unit.active_state === "active" || unit.active_state === "activating";
  const stopped = !active;
  const canToggleEnabled =
    unit.unit_file_state !== "static" && unit.unit_file_state !== "masked";
  return [
    { key: "start", label: ACTION_LABELS.start, disabled: active },
    { key: "stop", label: ACTION_LABELS.stop, disabled: stopped },
    { key: "restart", label: ACTION_LABELS.restart, disabled: false },
    { key: "reload", label: ACTION_LABELS.reload, disabled: !active },
    { type: "divider" },
    {
      key: unit.enabled ? "disable" : "enable",
      label: unit.enabled ? ACTION_LABELS.disable : ACTION_LABELS.enable,
      disabled: !canToggleEnabled,
    },
  ];
}

/** 根据操作决定是否需要确认 */
function confirmAction(
  unit: SystemdUnit,
  action: SystemdAction,
  label: string,
  onAction: ColumnOptions["onAction"],
) {
  if (!NEED_CONFIRM.has(action)) {
    onAction(unit.name, action, label);
    return;
  }
  appModal().confirm({
    title: `确认${label} ${unit.name}？`,
    content:
      action === "stop"
        ? "停止后该服务提供的功能会立即中断。"
        : action === "restart"
          ? "重启期间服务会短暂中断，请确认当前没有正在执行的关键任务。"
          : "关闭开机自启后，服务器下次启动时该服务不会自动运行。",
    okText: label,
    okButtonProps: { danger: action !== "enable" },
    cancelText: "取消",
    onOk: () => onAction(unit.name, action, label),
  });
}

export function SystemdColumns({
  busyUnit,
  onDetail,
  onAction,
}: ColumnOptions): ColumnsType<SystemdUnit> {
  return [
    {
      title: "状态",
      dataIndex: "active_state",
      width: 112,
      filters: [
        { text: "运行中", value: "active" },
        { text: "已停止", value: "inactive" },
        { text: "运行失败", value: "failed" },
      ],
      onFilter: (value, record) =>
        value === "active" ? record.running : record.active_state === value,
      render: (_, unit) => <SystemdStateTag unit={unit} />,
    },
    {
      title: "服务名称",
      dataIndex: "name",
      width: 270,
      sorter: (a, b) => a.name.localeCompare(b.name),
      render: (name: string, unit) => (
        <Space size={6}>
          <button
            type="button"
            className="sd-unit-name"
            onClick={() => onDetail(name)}
          >
            {name}
          </button>
          {!unit.actionable && <Tag color="default">不可操作</Tag>}
        </Space>
      ),
    },
    {
      title: "描述",
      dataIndex: "description",
      ellipsis: true,
      render: (text: string) => (
        <Tooltip title={text}>
          <span className="sd-description">{text || "-"}</span>
        </Tooltip>
      ),
    },
    {
      title: "开机自启",
      dataIndex: "enabled",
      width: 112,
      render: (_, unit) => {
        const meta = systemdEnabledMeta(unit);
        return <Tag color={meta.color}>{meta.label}</Tag>;
      },
    },
    {
      title: "操作",
      width: 140,
      fixed: "right",
      render: (_, unit) => {
        const items = actionItems(unit);
        return (
          <Space size={2}>
            <Button
              type="link"
              size="small"
              onClick={() => onDetail(unit.name)}
            >
              详情
            </Button>
            <Dropdown
              trigger={["click"]}
              menu={{
                items,
                onClick: ({ key }) => {
                  if (!unit.actionable) return;
                  const action = key as SystemdAction;
                  confirmAction(unit, action, ACTION_LABELS[action], onAction);
                },
              }}
              disabled={!unit.actionable}
            >
              <Button type="link" size="small" loading={busyUnit === unit.name}>
                操作
              </Button>
            </Dropdown>
          </Space>
        );
      },
    },
  ];
}
