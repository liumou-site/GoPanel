/** 单实例监控卡片：类型标签、在线状态、采集信息与指标分组 */
import { Badge, Card, Tag } from "antd";
import dayjs from "dayjs";
import type { DatabaseMonitor, MonitorGroup } from "@/types/database/response";
import { TYPE_META } from "./monitorUtils";

export function MonitorCard({ row }: { row: DatabaseMonitor }) {
  const meta = TYPE_META[row.type] ?? { label: row.type, color: "default" };
  return (
    <Card
      size="small"
      className={`db-monitor-card${row.online ? "" : " db-monitor-card--offline"}`}
    >
      <div className="db-monitor-head">
        <div className="db-monitor-title">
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
        </div>
        <Badge
          status={row.online ? "processing" : "error"}
          text={row.online ? "在线" : "离线"}
        />
      </div>

      <div className="db-monitor-meta">
        <span className="db-monitor-target" title={row.target}>
          {row.target || "-"}
        </span>
        {row.version && <span>v{row.version}</span>}
        <span>{row.latency_ms} ms</span>
        <span>{dayjs(row.collected_at * 1000).format("HH:mm:ss")}</span>
      </div>

      {row.online ? (
        row.groups.map((group) => (
          <MonitorGroupBlock key={group.title} group={group} />
        ))
      ) : (
        <div className="db-monitor-offline-msg" title={row.message}>
          {row.message || "无法连接该实例"}
        </div>
      )}
    </Card>
  );
}

/** 指标分组：标题 + 自适应指标网格 */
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
