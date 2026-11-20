/** GPU 监控卡片：NVIDIA 各卡的利用率、显存、温度、功耗与频率。
 *  数据来自后端 nvidia-smi 采集；无 GPU / 驱动缺失时整卡隐藏。 */
import { Card, Progress, Tag, Tooltip } from "antd";
import { ThunderboltOutlined } from "@ant-design/icons";
import type { GPUInfo } from "@/types/system/response";
import { formatPercent, formatSize, usageStatus } from "./duration";

interface Props {
  gpus?: GPUInfo[] | null; /** GPU 指标（空数组时整卡隐藏） */
  loading?: boolean; /** 加载中状态（可选） */
}

/** 温度告警色：≥85 高温、≥70 偏高、其余正常 */
function tempColor(celsius: number): string {
  if (celsius >= 85) return "red";
  if (celsius >= 70) return "orange";
  return "green";
}

/** 功耗 / 风扇 / 频率等可选值展示，驱动未返回时显示占位 */
function valueText(value: number, unit: string, digits = 0): string {
  if (!value || value <= 0) return "—";
  return `${value.toFixed(digits)} ${unit}`;
}

function GpuItem({ gpu }: { gpu: GPUInfo }) {
  const memoryPercent =
    gpu.memory_total > 0
      ? (gpu.memory_used / gpu.memory_total) * 100
      : gpu.memory_util;
  return (
    <div className="host-gpu-item">
      <div className="host-gpu-item__head">
        <Tooltip title={gpu.uuid || gpu.name}>
          <span className="host-gpu-item__name">
            {gpu.name || `GPU ${gpu.index}`}
          </span>
        </Tooltip>
        <Tag color="blue" className="host-gpu-item__index">
          GPU {gpu.index}
        </Tag>
        {gpu.temperature > 0 ? (
          <Tag color={tempColor(gpu.temperature)}>
            {gpu.temperature.toFixed(0)}°C
          </Tag>
        ) : null}
      </div>
      <div className="host-gpu-item__body">
        <Progress
          type="dashboard"
          size={92}
          percent={Math.min(100, Math.max(0, gpu.utilization))}
          status={usageStatus(gpu.utilization)}
          format={(value) => formatPercent(value)}
        />
        <div className="host-gpu-item__stats">
          <div className="host-gpu-stat">
            <span>显存</span>
            <b>
              {gpu.memory_total > 0
                ? `${formatSize(gpu.memory_used)} / ${formatSize(gpu.memory_total)}`
                : "—"}
            </b>
          </div>
          <Progress
            percent={Math.min(100, Math.max(0, memoryPercent))}
            showInfo={false}
            size="small"
            status={usageStatus(memoryPercent)}
          />
          <div className="host-gpu-item__meta">
            <span>功耗 {valueText(gpu.power_draw, "W", 0)}</span>
            {gpu.power_limit > 0 ? (
              <span className="host-gpu-item__meta-sub">
                上限 {gpu.power_limit.toFixed(0)} W
              </span>
            ) : null}
            <span>风扇 {valueText(gpu.fan_speed, "%")}</span>
            <span>核心 {valueText(gpu.graphics_clock, "MHz")}</span>
            {gpu.memory_clock > 0 ? (
              <span className="host-gpu-item__meta-sub">
                显存 {gpu.memory_clock.toFixed(0)} MHz
              </span>
            ) : null}
          </div>
        </div>
      </div>
    </div>
  );
}

export default function GpuCard({ gpus, loading }: Props) {
  if (!gpus?.length) return null;
  return (
    <Card
      title="GPU 监控"
      size="small"
      loading={loading}
      extra={
        <Tooltip title="数据来自 nvidia-smi，每秒随实时指标刷新">
          <span className="host-metric__extra">
            <ThunderboltOutlined /> {gpus.length} 卡
          </span>
        </Tooltip>
      }
    >
      <div className="host-gpu-grid">
        {gpus.map((gpu) => (
          <GpuItem key={gpu.uuid || `${gpu.index}-${gpu.name}`} gpu={gpu} />
        ))}
      </div>
    </Card>
  );
}
