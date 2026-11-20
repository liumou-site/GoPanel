/** systemd 服务状态与自启状态展示映射 */

import { Tag } from "antd";
import type { SystemdUnit } from "@/types/systemd/response";

interface StateMeta {
  color: string;
  label: string;
}

/** 运行状态 → 文案与颜色 */
export function systemdStateMeta(unit?: SystemdUnit | null): StateMeta {
  if (!unit) return { color: "default", label: "未知" };
  if (unit.failed || unit.active_state === "failed") {
    return { color: "error", label: "运行失败" };
  }
  switch (unit.active_state) {
    case "active":
      return unit.sub_state === "exited"
        ? { color: "success", label: "已退出" }
        : { color: "success", label: "运行中" };
    case "activating":
      return { color: "processing", label: "启动中" };
    case "deactivating":
      return { color: "warning", label: "停止中" };
    case "reloading":
      return { color: "processing", label: "重载中" };
    case "inactive":
      return { color: "warning", label: "已停止" };
    case "unknown":
      return { color: "default", label: "未知" };
    default:
      return { color: "default", label: unit.active_state || "未知" };
  }
}

/** unit file 状态 → 自启文案 */
export function systemdEnabledMeta(unit: SystemdUnit): StateMeta {
  switch (unit.unit_file_state) {
    case "enabled":
    case "enabled-runtime":
      return { color: "processing", label: "已开启" };
    case "disabled":
      return { color: "default", label: "未开启" };
    case "static":
      return { color: "default", label: "静态" };
    case "masked":
      return { color: "error", label: "已屏蔽" };
    case "generated":
      return { color: "default", label: "自动生成" };
    case "transient":
      return { color: "default", label: "临时" };
    default:
      return { color: "default", label: unit.unit_file_state || "未知" };
  }
}

/** 运行状态标签（带状态点） */
export function SystemdStateTag({ unit }: { unit: SystemdUnit }) {
  const meta = systemdStateMeta(unit);
  return (
    <Tag color={meta.color} className="sd-state-tag">
      <span className={`sd-state-dot sd-state-${meta.color}`} />
      {meta.label}
    </Tag>
  );
}
