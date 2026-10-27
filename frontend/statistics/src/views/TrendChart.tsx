/** 新增安装趋势（最近 30 天）：echarts 折线，窄屏自适应 */
import { useEffect, useRef } from "react";
import { Card, Empty } from "antd";
import * as echarts from "echarts/core";
import { LineChart } from "echarts/charts";
import {
  GridComponent,
  TooltipComponent,
  type GridComponentOption,
  type TooltipComponentOption,
} from "echarts/components";
import { CanvasRenderer } from "echarts/renderers";
import type { TrendPoint } from "@/types";

echarts.use([LineChart, GridComponent, TooltipComponent, CanvasRenderer]);

type ChartOption = echarts.ComposeOption<
  GridComponentOption | TooltipComponentOption
>;

export default function TrendChart({ points }: { points: TrendPoint[] }) {
  const boxRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<echarts.ECharts | null>(null);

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
      tooltip: { trigger: "axis" },
      xAxis: {
        type: "category",
        boundaryGap: false,
        data: points.map((item) => item.date.slice(5)),
        axisLabel: { fontSize: 10 },
      },
      yAxis: { type: "value", minInterval: 1, axisLabel: { fontSize: 10 } },
      series: [
        {
          name: "新增安装",
          type: "line",
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.15 },
          data: points.map((item) => item.installs),
        },
      ],
    };
    chart.setOption(option, true);
  }, [points]);

  return (
    <Card size="small" title="最近 30 天新增安装">
      {points.length === 0 ? (
        <Empty description="暂无数据" image={Empty.PRESENTED_IMAGE_SIMPLE} />
      ) : (
        <div className="stat-chart" ref={boxRef} />
      )}
    </Card>
  );
}
