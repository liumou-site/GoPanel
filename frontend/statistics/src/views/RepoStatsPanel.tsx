/** 开源社区数据：CNB / GitHub 仓库的收藏、Fork、提交次数当前数量 + 最近 30 天趋势 */
import { useEffect, useMemo, useRef } from "react";
import type { CSSProperties, ReactNode } from "react";
import { Card, Empty, Statistic, Tooltip, Typography } from "antd";
import {
  CodeOutlined,
  ForkOutlined,
  GithubOutlined,
  GlobalOutlined,
  StarOutlined,
} from "@ant-design/icons";
import * as echarts from "echarts/core";
import { LineChart } from "echarts/charts";
import {
  GridComponent,
  LegendComponent,
  TooltipComponent,
  type GridComponentOption,
  type LegendComponentOption,
  type TooltipComponentOption,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import { useTheme } from "@/context/ThemeContext";
import { formatDateTime, formatNumber } from "@/utils/format";
import type { RepoStats } from "@/types";

echarts.use([
  LineChart,
  GridComponent,
  LegendComponent,
  TooltipComponent,
  CanvasRenderer,
]);

type ChartOption = echarts.ComposeOption<
  GridComponentOption | LegendComponentOption | TooltipComponentOption
>;

/** 趋势图四条序列：平台 × 指标 */
const SERIES = [
  { platform: "cnb", metric: "stars", name: "CNB 收藏", color: "#0a84ff" },
  { platform: "cnb", metric: "forks", name: "CNB Fork", color: "#5e5ce6" },
  {
    platform: "github",
    metric: "stars",
    name: "GitHub 收藏",
    color: "#30d158",
  },
  {
    platform: "github",
    metric: "forks",
    name: "GitHub Fork",
    color: "#ff9f0a",
  },
] as const;

/** 平台展示名与图标 */
const PLATFORM_META: Record<string, { label: string; icon: ReactNode }> = {
  cnb: { label: "CNB", icon: <GlobalOutlined /> },
  github: { label: "GitHub", icon: <GithubOutlined /> },
};

interface RepoCard {
  key: string;
  label: string;
  value: number;
  tip: string;
  icon: ReactNode;
  color: string;
}

/** 把仓库指标拆成六张数字卡（每个平台：收藏 + Fork + 提交次数） */
function cardsOf(stats: RepoStats[]): RepoCard[] {
  const cards: RepoCard[] = [];
  for (const item of stats) {
    const meta = PLATFORM_META[item.platform] ?? {
      label: item.platform,
      icon: <GlobalOutlined />,
    };
    const updated = item.updated_at
      ? `更新于 ${formatDateTime(item.updated_at)}`
      : "等待首次采集";
    const accent =
      item.platform === "github" ? "var(--success)" : "var(--accent)";
    cards.push({
      key: `${item.platform}-stars`,
      label: `${meta.label} 收藏`,
      value: item.stars,
      tip: `${item.repo} 当前收藏（Star）数，${updated}`,
      icon: <StarOutlined />,
      color: accent,
    });
    cards.push({
      key: `${item.platform}-forks`,
      label: `${meta.label} Fork`,
      value: item.forks,
      tip: `${item.repo} 当前 Fork 数，${updated}`,
      icon: <ForkOutlined />,
      color: item.platform === "github" ? "var(--warning)" : "var(--accent-2)",
    });
    cards.push({
      key: `${item.platform}-commits`,
      label: `${meta.label} 提交数`,
      value: item.commits,
      tip: `${item.repo} 默认分支当前提交总数，${updated}`,
      icon: <CodeOutlined />,
      color: item.platform === "github" ? "var(--accent)" : "var(--accent-3)",
    });
  }
  return cards;
}

/** 取趋势日期轴（各平台趋势点日期一致，取第一条） */
function datesOf(stats: RepoStats[]): string[] {
  return stats[0]?.trend.map((point) => point.date) ?? [];
}

/** 取某平台某指标的趋势值序列 */
function seriesValues(
  stats: RepoStats[],
  platform: string,
  metric: "stars" | "forks",
): number[] {
  const target = stats.find((item) => item.platform === platform);
  return target?.trend.map((point) => point[metric]) ?? [];
}

export default function RepoStatsPanel({ stats }: { stats: RepoStats[] }) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<echarts.ECharts | null>(null);
  const { isDark } = useTheme();

  const cards = useMemo(() => cardsOf(stats), [stats]);
  const dates = useMemo(() => datesOf(stats), [stats]);
  const hasData = stats.some((item) => item.updated_at > 0);
  const latestUpdated = Math.max(0, ...stats.map((item) => item.updated_at));

  /** 图表配色跟随主题（与管理中心设计令牌同值） */
  const palette = useMemo(
    () =>
      isDark
        ? {
            text: "rgba(238,242,255,0.6)",
            axis: "rgba(255,255,255,0.12)",
            split: "rgba(255,255,255,0.06)",
            tooltip: "rgba(20,23,36,0.94)",
          }
        : {
            text: "rgba(18,22,38,0.58)",
            axis: "rgba(18,22,38,0.12)",
            split: "rgba(18,22,38,0.08)",
            tooltip: "rgba(255,255,255,0.96)",
          },
    [isDark],
  );

  useEffect(() => {
    if (!boxRef.current) return undefined;
    const chart = echarts.init(boxRef.current);
    chartRef.current = chart;
    const onResize = () => chart.resize();
    window.addEventListener("resize", onResize);
    return () => {
      window.removeEventListener("resize", onResize);
      chart.dispose();
      chartRef.current = null;
    };
  }, []);

  useEffect(() => {
    const chart = chartRef.current;
    if (!chart || !hasData || dates.length === 0) return;
    const option: ChartOption = {
      grid: { left: 8, right: 16, top: 36, bottom: 8, containLabel: true },
      legend: {
        top: 0,
        icon: "roundRect",
        itemWidth: 12,
        itemHeight: 4,
        textStyle: { color: palette.text, fontSize: 11 },
      },
      tooltip: {
        trigger: "axis",
        backgroundColor: palette.tooltip,
        borderColor: palette.axis,
        borderWidth: 1,
        textStyle: { color: palette.text, fontSize: 12 },
        extraCssText:
          "backdrop-filter: blur(14px); border-radius: 14px; box-shadow: 0 10px 40px rgba(0,0,0,0.25);",
      },
      xAxis: {
        type: "category",
        boundaryGap: false,
        data: dates.map((date) => date.slice(5)),
        axisTick: { show: false },
        axisLine: { lineStyle: { color: palette.axis } },
        axisLabel: { color: palette.text, fontSize: 11 },
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        axisLine: { show: false },
        axisTick: { show: false },
        axisLabel: { color: palette.text, fontSize: 11 },
        splitLine: { lineStyle: { color: palette.split, type: "dashed" } },
      },
      series: SERIES.map((item) => ({
        name: item.name,
        type: "line",
        smooth: true,
        showSymbol: false,
        lineStyle: { color: item.color, width: 2 },
        itemStyle: { color: item.color },
        data: seriesValues(stats, item.platform, item.metric),
      })),
    };
    chart.setOption(option, true);
  }, [stats, dates, hasData, palette]);

  return (
    <div>
      <div className="stat-cards" style={{ marginBottom: 16 }}>
        {cards.length === 0
          ? Array.from({ length: 4 }, (_, index) => (
              <Card
                key={index}
                size="small"
                className="stat-overview-card"
                loading
              />
            ))
          : cards.map((item) => (
              <Tooltip key={item.key} title={item.tip}>
                <Card size="small" hoverable className="stat-overview-card">
                  <div className="stat-overview-inner">
                    <div
                      className="stat-overview-icon"
                      style={
                        {
                          color: item.color,
                          "--stat-color": item.color,
                        } as CSSProperties
                      }
                    >
                      {item.icon}
                    </div>
                    <div className="stat-overview-content">
                      <Statistic
                        title={item.label}
                        value={formatNumber(item.value)}
                      />
                    </div>
                  </div>
                </Card>
              </Tooltip>
            ))}
      </div>
      <Card
        size="small"
        className="stat-panel-card"
        title={
          <span className="stat-card-title">
            <span style={{ color: "var(--accent)" }}>
              <StarOutlined />
            </span>
            CNB / GitHub 收藏与 Fork 趋势
          </span>
        }
        extra={
          <Typography.Text type="secondary" style={{ fontSize: 12 }}>
            {latestUpdated
              ? `更新于 ${formatDateTime(latestUpdated)}`
              : "按日快照"}
          </Typography.Text>
        }
      >
        <div className="stat-chart-wrap">
          <div className="stat-chart" ref={boxRef} />
          {!hasData ? (
            <div className="stat-chart-empty">
              <Empty
                description="暂无数据（等待首次采集）"
                image={Empty.PRESENTED_IMAGE_SIMPLE}
              />
            </div>
          ) : null}
        </div>
      </Card>
    </div>
  );
}
