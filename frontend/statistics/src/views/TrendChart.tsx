/** 新增安装趋势（最近 30 天）：echarts 折线，主题色随明暗切换，窄屏自适应 */
import { useEffect, useMemo, useRef } from "react";
import { Card, Empty, Typography } from "antd";
import { LineChartOutlined } from "@ant-design/icons";
import * as echarts from "echarts/core";
import { LineChart } from "echarts/charts";
import {
  GridComponent,
  TooltipComponent,
  type GridComponentOption,
  type TooltipComponentOption,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import { useTheme } from "@/context/ThemeContext";
import type { TrendPoint } from "@/types";

echarts.use([LineChart, GridComponent, TooltipComponent, CanvasRenderer]);

type ChartOption = echarts.ComposeOption<
  GridComponentOption | TooltipComponentOption
>;

export default function TrendChart({ points }: { points: TrendPoint[] }) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<echarts.ECharts | null>(null);
  const { isDark } = useTheme();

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
    if (!chart || points.length === 0) return;
    const option: ChartOption = {
      grid: { left: 8, right: 16, top: 24, bottom: 8, containLabel: true },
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
        data: points.map((item) => item.date.slice(5)),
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
      series: [
        {
          name: "新增安装",
          type: "line",
          smooth: true,
          showSymbol: false,
          lineStyle: { color: "#0a84ff", width: 3 },
          itemStyle: { color: "#0a84ff" },
          areaStyle: {
            color: {
              type: "linear",
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: "rgba(10,132,255,0.34)" },
                { offset: 1, color: "rgba(10,132,255,0)" },
              ],
            },
          },
          data: points.map((item) => item.installs),
        },
      ],
    };
    chart.setOption(option, true);
  }, [points, palette]);

  return (
    <Card
      size="small"
      className="stat-panel-card stat-trend-card"
      title={
        <span className="stat-card-title">
          <span style={{ color: "var(--accent)" }}>
            <LineChartOutlined />
          </span>
          最近 30 天新增安装
        </span>
      }
      extra={
        <Typography.Text type="secondary" style={{ fontSize: 12 }}>
          按日聚合
        </Typography.Text>
      }
    >
      <div className="stat-chart-wrap">
        <div className="stat-chart" ref={boxRef} />
        {points.length === 0 ? (
          <div className="stat-chart-empty">
            <Empty
              description="暂无数据"
              image={Empty.PRESENTED_IMAGE_SIMPLE}
            />
          </div>
        ) : null}
      </div>
    </Card>
  );
}
