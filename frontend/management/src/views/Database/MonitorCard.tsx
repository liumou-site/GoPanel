/** 单实例监控卡片（紧凑形态）：类型标签、在线状态与主要指标，点击看完整详情 */
import { Badge, Card, Tag } from "antd";
import dayjs from "dayjs";
import type { DatabaseMonitor } from "@/types/database/response";
import { TYPE_META, primaryMetrics } from "./monitorUtils";
import { engineColor, engineLabel } from "./engineLabel";

interface Props {
  row: DatabaseMonitor;
  /** 点击卡片打开详情弹窗（完整指标随类型分组渲染） */
  onDetail: (row: DatabaseMonitor) => void;
}

export function MonitorCard({ row, onDetail }: Props) {
  const meta = TYPE_META[row.type] ?? { label: row.type, color: "default" };
  return (
    <Card
      size="small"
      className={`db-monitor-card${row.online ? "" : " db-monitor-card--offline"}`}
      onClick={() => onDetail(row)}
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
          {row.engine && (
            <Tag color={engineColor(row.engine)}>
              {engineLabel(row.engine, row.engine_owner)}
            </Tag>
          )}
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
        <>
          <div className="db-monitor-primary">
            {primaryMetrics(row).map((m) => (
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
          <div className="db-monitor-more" title="点击查看完整指标">
            更多指标 ›
          </div>
        </>
      ) : (
        <div className="db-monitor-offline-msg" title={row.message}>
          {row.message || "无法连接该实例"}
        </div>
      )}
    </Card>
  );
}
