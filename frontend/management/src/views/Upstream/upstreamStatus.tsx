/** 上游列表的在线状态 / 启停状态渲染 */

import { Tag, Tooltip } from "antd";
import { formatDateTime } from "@/utils/format";
import "./upstreamStatus.css";

/** 在线状态呼吸灯（悬停显示最后检查时间；上游与节点资源通用） */
export function renderOnline(v: string, record: { last_check_at?: number }) {
  const online = v === "on";
  const unknown = v !== "on" && v !== "off";
  const label = unknown ? "未探测" : online ? "在线" : "离线";
  return (
    <Tooltip
      title={
        record.last_check_at
          ? `最后检查: ${formatDateTime(record.last_check_at * 1000)}`
          : "未检查"
      }
    >
      <span
        className={[
          "upstream-status-light",
          online ? "is-online" : unknown ? "is-unknown" : "is-offline",
        ].join(" ")}
        aria-label={label}
      >
        <span className="upstream-status-light-dot" aria-hidden="true" />
        <span>{label}</span>
      </span>
    </Tooltip>
  );
}

/** 启用 / 禁用状态标签 */
export function renderStatus(v: string) {
  return (
    <Tag color={v === "enabled" ? "blue" : "default"}>
      {v === "enabled" ? "启用" : "禁用"}
    </Tag>
  );
}
