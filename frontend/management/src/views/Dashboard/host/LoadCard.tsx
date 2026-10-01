/** 系统负载卡片：1/5/15 分钟表盘 + 负载结论（按核心数折算） */
import { Card, Col, Progress, Row, Tooltip } from "antd";
import type { HostMetrics } from "@/types/system/response";
import { formatPercent, usageStatus } from "./duration";

interface Props {
  metrics?: HostMetrics | null; /** 主机指标数据（可选） */
  loading?: boolean; /** 加载中状态（可选） */
  /** CPU 核心数（用于折算每核负载与负载结论） */
  cpuCores?: number;
}

const loadRows = [
  {
    key: "1 分钟",
    value: (m: HostMetrics) => m.load1,
    pct: (m: HostMetrics) => m.load1_pct,
  },
  {
    key: "5 分钟",
    value: (m: HostMetrics) => m.load5,
    pct: (m: HostMetrics) => m.load5_pct,
  },
  {
    key: "15 分钟",
    value: (m: HostMetrics) => m.load15,
    pct: (m: HostMetrics) => m.load15_pct,
  },
] as const;

/** 负载结论：取 1/5/15 分钟最重值（折算百分比）判级 */
function loadVerdict(pct: number): {
  label: string; /** 负载结论文字 */
  status: "exception" | "active" | "normal"; /** 负载等级状态 */
} {
  if (pct >= 80) return { label: "过载", status: "exception" };
  if (pct >= 60) return { label: "压力", status: "active" };
  if (pct >= 30) return { label: "正常", status: "normal" };
  return { label: "空闲", status: "normal" };
}

export default function LoadCard({ metrics, loading, cpuCores }: Props) {
  // 取三个负载折算百分比的最大值作为结论依据
  const maxPct = metrics
    ? Math.max(metrics.load1_pct, metrics.load5_pct, metrics.load15_pct)
    : 0;
  const verdict = loadVerdict(maxPct);

  return (
    <Card
      title="系统负载"
      size="small"
      loading={loading}
      extra={
        <span className="host-metric__extra">
          {verdict.label} · {cpuCores ? `${cpuCores} 核折算` : "按核心数折算"}
        </span>
      }
    >
      <Row gutter={[16, 16]}>
        {loadRows.map((row) => {
          const percent = metrics ? row.pct(metrics) : 0;
          const perCore =
            metrics && cpuCores ? row.value(metrics) / cpuCores : 0;
          return (
            <Col xs={12} md={6} key={row.key}>
              <Tooltip title={`平均负载 ${metrics ? row.value(metrics) : 0}`}>
                <div style={{ textAlign: "center" }}>
                  <Progress
                    type="dashboard"
                    size={88}
                    percent={Math.min(100, percent)}
                    status={usageStatus(percent)}
                    format={() => formatPercent(percent)}
                  />
                  <div className="host-metric__extra">{row.key}</div>
                  <div className="host-metric__extra">
                    每核 {perCore.toFixed(2)}
                  </div>
                </div>
              </Tooltip>
            </Col>
          );
        })}
        {/* 负载结论表盘 */}
        <Col xs={12} md={6}>
          <div style={{ textAlign: "center" }}>
            <Progress
              type="dashboard"
              size={88}
              percent={Math.min(100, maxPct)}
              status={verdict.status}
              format={() => verdict.label}
            />
            <div className="host-metric__extra">负载结论</div>
            <div className="host-metric__extra">
              {cpuCores ? `${cpuCores} 核折算` : "按核心数折算"}
            </div>
          </div>
        </Col>
      </Row>
    </Card>
  );
}
