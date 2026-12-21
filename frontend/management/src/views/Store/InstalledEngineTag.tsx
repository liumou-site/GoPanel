/** 已安装容器应用的引擎归属标签：沿用容器列表的引擎名称 / 颜色口径。 */
import { Tag, Tooltip } from "antd";
import { ownerLabel } from "../Container/containerColumnsShared";
import type { StoreInstalledItem } from "@/types/store/response";

/** 引擎标签颜色（与容器列表「归属」列保持一致） */
function engineTagColor(engine?: string) {
  switch (engine) {
    case "podman":
      return "purple";
    case "kiri":
      return "blue";
    case "lxc":
      return "orange";
    default:
      return "default";
  }
}

export default function InstalledEngineTag({
  item,
}: {
  item: StoreInstalledItem; /** 已安装应用数据（必填） */
}) {
  const engine = String(item.engine || "").trim();
  if (!engine) return null;
  const label = ownerLabel(engine, item.engine_owner);
  return (
    <Tooltip title={`容器引擎：${label}`}>
      <Tag color={engineTagColor(engine)}>{label}</Tag>
    </Tooltip>
  );
}
