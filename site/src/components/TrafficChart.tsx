import { useId } from 'react';

interface TrafficChartProps {
  values: number[];
  height?: number;
  stroke?: string;
  showGrid?: boolean;
}

const W = 600;

function buildLine(values: number[], h: number): string {
  const pad = 8;
  const step = W / Math.max(1, values.length - 1);
  const pts = values.map((v, i) => ({
    x: i * step,
    y: h - pad - (Math.max(4, Math.min(100, v)) / 100) * (h - pad * 2),
  }));
  if (pts.length === 0) return '';
  let d = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`;
  for (let i = 1; i < pts.length; i += 1) {
    const prev = pts[i - 1];
    const cur = pts[i];
    const cx = (prev.x + cur.x) / 2;
    d += ` C ${cx.toFixed(1)} ${prev.y.toFixed(1)}, ${cx.toFixed(1)} ${cur.y.toFixed(1)}, ${cur.x.toFixed(1)} ${cur.y.toFixed(1)}`;
  }
  return d;
}

/** 平滑面积折线图：用于演示台的实时流量曲线 */
export function TrafficChart({ values, height = 190, stroke = 'var(--brand-light)', showGrid = true }: TrafficChartProps) {
  const uid = useId().replace(/:/g, '');
  const line = buildLine(values, height);
  const area = `${line} L ${W} ${height} L 0 ${height} Z`;

  return (
    <svg
      className="traffic-chart"
      viewBox={`0 0 ${W} ${height}`}
      preserveAspectRatio="none"
      role="img"
      aria-label="协议实时流量示意曲线"
    >
      <defs>
        <linearGradient id={`fill-${uid}`} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={stroke} stopOpacity="0.34" />
          <stop offset="100%" stopColor={stroke} stopOpacity="0" />
        </linearGradient>
      </defs>
      {showGrid &&
        [0.25, 0.5, 0.75].map((p) => (
          <line
            key={p}
            x1="0"
            x2={W}
            y1={height * p}
            y2={height * p}
            stroke="currentColor"
            strokeOpacity="0.08"
            strokeDasharray="4 6"
          />
        ))}
      <path d={area} fill={`url(#fill-${uid})`} />
      <path d={line} fill="none" stroke={stroke} strokeWidth="2.4" strokeLinecap="round" />
    </svg>
  );
}