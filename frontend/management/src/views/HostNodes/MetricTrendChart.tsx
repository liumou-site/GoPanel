/**
 * 指标趋势折线图（自绘 SVG）
 *
 * 为什么不用图表库：这里只需要「一条折线 + 悬停读数」，引入图表库会把它
 * 一起打进主机节点页的 chunk；自绘不到 200 行，颜色与字体直接跟随项目主题变量。
 *
 * 交互：鼠标在图上移动时定位最近的点，画竖线并显示该点时间与读数；
 * 移出即恢复。数据为空时画一条水平占位提示。
 */
import { useMemo, useRef, useState } from "react";

export interface TrendPoint {
  /** 采样点时间（Unix 秒） */
  at: number;
  /** 采样点数值 */
  value: number;
}

interface Props {
  /** 曲线点（按时间升序） */
  points: TrendPoint[];
  /** 折线颜色（CSS 颜色值，建议用主题变量） */
  color: string;
  /** 数值格式化（轴刻度与悬停读数共用） */
  format: (value: number) => string;
  /** 固定上限（百分比类传 100）；不传则按数据自适应 */
  max?: number;
  /** 空数据提示 */
  emptyText?: string;
}

/** 画布尺寸与内边距（viewBox 坐标系） */
const W = 340;
const H = 132;
const PAD = { top: 14, right: 10, bottom: 22, left: 48 };

/** 取「好看」的坐标上限：向上取整到 1/2/5 × 10^n */
function niceCeil(value: number): number {
  if (value <= 0) return 1;
  const exp = Math.floor(Math.log10(value));
  const base = Math.pow(10, exp);
  const frac = value / base;
  const step = frac <= 1 ? 1 : frac <= 2 ? 2 : frac <= 5 ? 5 : 10;
  return step * base;
}

/** 坐标轴时间标签（HH:MM） */
function axisClock(at: number): string {
  const d = new Date(at * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

/** 悬停读数时间（MM-DD HH:MM） */
function fullClock(at: number): string {
  const d = new Date(at * 1000);
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export default function MetricTrendChart({
  points,
  color,
  format,
  max,
  emptyText = "暂无数据",
}: Props) {
  const [active, setActive] = useState<number | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);

  const plotW = W - PAD.left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;

  /** 坐标上限：给定固定上限时至少用它，数据超过时抬高以免画到框外 */
  const top = useMemo(() => {
    const peak = points.reduce((acc, p) => Math.max(acc, p.value), 0);
    const fixed = max ?? 0;
    return niceCeil(Math.max(peak, fixed));
  }, [points, max]);

  const xOf = (index: number) =>
    points.length <= 1
      ? PAD.left + plotW / 2
      : PAD.left + (index / (points.length - 1)) * plotW;
  const yOf = (value: number) =>
    PAD.top + plotH - Math.min(1, Math.max(0, value / top)) * plotH;

  const linePath = useMemo(
    () =>
      points
        .map(
          (p, i) =>
            `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)} ${yOf(p.value).toFixed(1)}`,
        )
        .join(" "),
    // top 变化会改变 y 坐标，必须进依赖
    [points, top], // eslint-disable-line react-hooks/exhaustive-deps
  );

  const areaPath = useMemo(() => {
    if (points.length === 0) return "";
    const bottom = PAD.top + plotH;
    return `${linePath} L${xOf(points.length - 1).toFixed(1)} ${bottom} L${xOf(0).toFixed(1)} ${bottom} Z`;
  }, [linePath, points.length, top]); // eslint-disable-line react-hooks/exhaustive-deps

  /** 鼠标位置 → 最近的数据点索引 */
  const handleMove = (event: React.MouseEvent<SVGSVGElement>) => {
    const rect = svgRef.current?.getBoundingClientRect();
    if (!rect || rect.width === 0 || points.length === 0) return;
    const svgX = ((event.clientX - rect.left) / rect.width) * W;
    const ratio = (svgX - PAD.left) / (plotW || 1);
    const index = Math.round(
      Math.min(1, Math.max(0, ratio)) * (points.length - 1),
    );
    setActive(index);
  };

  const activePoint = active !== null ? points[active] : undefined;
  const ticks = [0, top / 2, top];

  return (
    <div className="hostnode-trend">
      <svg
        ref={svgRef}
        viewBox={`0 0 ${W} ${H}`}
        width="100%"
        role="img"
        onMouseMove={handleMove}
        onMouseLeave={() => setActive(null)}
      >
        {ticks.map((tick) => (
          <g key={tick}>
            <line
              x1={PAD.left}
              x2={W - PAD.right}
              y1={yOf(tick)}
              y2={yOf(tick)}
              stroke="var(--glass-border)"
              strokeWidth={0.5}
            />
            <text
              x={PAD.left - 6}
              y={yOf(tick)}
              textAnchor="end"
              dominantBaseline="central"
              fontSize={10}
              fill="var(--text-3)"
            >
              {format(tick)}
            </text>
          </g>
        ))}

        {points.length === 0 ? (
          <text
            x={PAD.left + plotW / 2}
            y={PAD.top + plotH / 2}
            textAnchor="middle"
            dominantBaseline="central"
            fontSize={12}
            fill="var(--text-3)"
          >
            {emptyText}
          </text>
        ) : (
          <>
            <path d={areaPath} fill={color} opacity={0.12} />
            <path
              d={linePath}
              fill="none"
              stroke={color}
              strokeWidth={1.5}
              strokeLinejoin="round"
              strokeLinecap="round"
            />
            {activePoint && (
              <>
                <line
                  x1={xOf(active as number)}
                  x2={xOf(active as number)}
                  y1={PAD.top}
                  y2={PAD.top + plotH}
                  stroke={color}
                  strokeWidth={0.5}
                  strokeDasharray="3 3"
                />
                <circle
                  cx={xOf(active as number)}
                  cy={yOf(activePoint.value)}
                  r={3}
                  fill={color}
                />
              </>
            )}
          </>
        )}

        {points.length > 1 && (
          <>
            <text x={PAD.left} y={H - 8} fontSize={10} fill="var(--text-3)">
              {axisClock(points[0].at)}
            </text>
            <text
              x={PAD.left + plotW / 2}
              y={H - 8}
              textAnchor="middle"
              fontSize={10}
              fill="var(--text-3)"
            >
              {axisClock(points[Math.floor(points.length / 2)].at)}
            </text>
            <text
              x={W - PAD.right}
              y={H - 8}
              textAnchor="end"
              fontSize={10}
              fill="var(--text-3)"
            >
              {axisClock(points[points.length - 1].at)}
            </text>
          </>
        )}
      </svg>
      <div className="hostnode-trend-readout">
        {activePoint ? (
          <>
            <span className="hostnode-trend-time">
              {fullClock(activePoint.at)}
            </span>
            <span className="hostnode-trend-value" style={{ color }}>
              {format(activePoint.value)}
            </span>
          </>
        ) : (
          <span className="hostnode-trend-hint">
            鼠标移到曲线上查看具体数值
          </span>
        )}
      </div>
    </div>
  );
}
