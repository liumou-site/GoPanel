/** 上游列表的在线状态 / 启停状态渲染 */

import { Tag, Tooltip } from "antd";
import type { UpstreamItem } from "@/types/manager/network/response";
import { formatDateTime } from "@/utils/format";

/** 在线状态标签（悬停显示最后检查时间） */
export function renderOnline(v: string, record: UpstreamItem) {
  return (
    <Tooltip
      title={
        record.last_check_at
          ? `最后检查: ${formatDateTime(record.last_check_at * 1000)}`
          : "未检查"
      }
    >
      <Tag color={v === "on" ? "green" : "red"}>
        {v === "on" ? "在线" : "离线"}
      </Tag>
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
