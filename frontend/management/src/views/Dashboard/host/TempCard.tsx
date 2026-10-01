/** 温度监测卡片：CPU / 磁盘 / 内存温度（硬件不支持时整卡隐藏） */
import { Card, Empty, Tag, Tooltip } from "antd";
import { FireOutlined } from "@ant-design/icons";
import type { TempsMetric } from "@/types/system/response";

interface Props {
  temps?: TempsMetric | null; /** 温度数据（可选，不可用时整卡隐藏） */
  loading?: boolean; /** 加载中状态（可选） */
}

/** 温度告警色：≥75 高温、≥60 偏高、其余正常 */
function tempColor(celsius: number): string {
  if (celsius >= 75) return "red";
  if (celsius >= 60) return "orange";
  return "green";
}

export default function TempCard({ temps, loading }: Props) {
  if (!temps?.available) return null;
  const hasMemory = (temps.memory?.length ?? 0) > 0;
  const hasDisks = (temps.disks?.length ?? 0) > 0;

  return (
    <Card
      title="温度监测"
      size="small"
      loading={loading}
      extra={
        <Tooltip title="数据来自硬件温度传感器（hwmon / SMART），每 15 秒刷新">
          <span className="host-metric__extra">
            <FireOutlined /> 传感器
          </span>
        </Tooltip>
      }
    >
      <div className="host-temp-grid">
        {temps.cpu && (
          <div className="host-temp-item">
            <span className="host-temp-item__label">CPU</span>
            <Tag color={tempColor(temps.cpu.celsius)}>
              {temps.cpu.celsius.toFixed(1)}°C
            </Tag>
            <span className="host-temp-item__desc">{temps.cpu.label}</span>
          </div>
        )}
        {hasMemory &&
          temps.memory!.map((item) => (
            <div
              className="host-temp-item"
              key={`mem-${item.label}-${item.celsius}`}
            >
              <span className="host-temp-item__label">内存</span>
              <Tag color={tempColor(item.celsius)}>
                {item.celsius.toFixed(1)}°C
              </Tag>
              <span className="host-temp-item__desc">{item.label}</span>
            </div>
          ))}
        {hasDisks &&
          temps.disks!.map((disk) => (
            <div className="host-temp-item" key={`disk-${disk.device}`}>
              <span className="host-temp-item__label">{disk.device}</span>
              <Tag color={tempColor(disk.celsius)}>
                {disk.celsius.toFixed(1)}°C
              </Tag>
              <span className="host-temp-item__desc">
                {disk.source === "smartctl" ? "SMART" : "传感器"}
              </span>
            </div>
          ))}
      </div>
      {!temps.cpu && !hasMemory && !hasDisks && (
        <Empty
          description="未采集到温度"
          image={Empty.PRESENTED_IMAGE_SIMPLE}
        />
      )}
    </Card>
  );
}
