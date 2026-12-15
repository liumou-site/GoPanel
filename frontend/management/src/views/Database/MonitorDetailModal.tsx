/**
 * 数据库实例详情弹窗：完整监控指标。
 *
 * 列表卡片只放主要指标（见 monitorUtils 的 primaryMetrics），完整数据在
 * 这里展开 —— 指标分组由后端按实际数据库类型下发（MySQL / PostgreSQL /
 * Redis / MongoDB 各不相同），前端按 groups 原样渲染，不按类型写死布局。
 */

import { Badge, Drawer, Empty, Tag } from "antd";
import dayjs from "dayjs";
import type { DatabaseMonitor, MonitorGroup } from "@/types/database/response";
import { TYPE_META } from "./monitorUtils";
import { engineColor, engineLabel } from "./engineLabel";

interface Props {
  /** 详情实例（null = 关闭） */
  row: DatabaseMonitor | null;
  onClose: () => void;
}

export function MonitorDetailModal({ row, onClose }: Props) {
  if (!row) return null;
  const meta = TYPE_META[row.type] ?? { label: row.type, color: "default" };
  return (
    <Drawer
      title={
        <span className="db-detail-title">
          {row.node_name && (
            <Tag className="db-monitor-node" color="default">
              {row.node_name}
            </Tag>
          )}
          <span className="db-monitor-name" title={row.name}>
            {row.name}
          </span>
          <Tag color={meta.color} className="db-monitor-type">
            {meta.label}
          </Tag>
          {row.engine && (
            <Tag color={engineColor(row.engine)}>
              {engineLabel(row.engine, row.engine_owner)}
            </Tag>
          )}
          <Badge
            status={row.online ? "processing" : "error"}
            text={row.online ? "在线" : "离线"}
          />
        </span>
      }
      placement="right"
      width={520}
      open
      onClose={onClose}
      destroyOnHidden
    >
      <div className="db-monitor-meta">
        <span className="db-monitor-target" title={row.target}>
          {row.target || "-"}
        </span>
        {row.version && <span>v{row.version}</span>}
        <span>{row.latency_ms} ms</span>
        <span>{dayjs(row.collected_at * 1000).format("HH:mm:ss")} 采集</span>
      </div>

      {row.online ? (
        row.groups.length > 0 ? (
          row.groups.map((group) => (
            <MonitorGroupBlock key={group.title} group={group} />
          ))
        ) : (
          <Empty description="该类型暂无可用指标" />
        )
      ) : (
        <div className="db-monitor-offline-msg">
          {row.message || "无法连接该实例"}
        </div>
      )}
    </Drawer>
  );
}

/** 指标分组：标题 + 自适应指标网格（完整数据形态） */
function MonitorGroupBlock({ group }: { group: MonitorGroup }) {
  return (
    <div className="db-monitor-group">
      <div className="db-monitor-group-title">{group.title}</div>
      <div className="db-monitor-metrics">
        {group.metrics.map((m) => (
          <div
            key={m.key}
            className="db-monitor-metric"
            title={`${m.label}：${m.value}${m.unit}`}
          >
            <span className="db-monitor-metric-label">{m.label}</span>
            <span className="db-monitor-metric-value">
              {m.value}
              {m.unit && <em>{m.unit}</em>}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}
