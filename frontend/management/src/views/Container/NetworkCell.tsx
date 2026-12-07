/** 容器网络流量单元格：累计收发 + 实时速率，悬浮展示明细。 */
import { Tooltip } from "antd";
import type { DockerContainerStat } from "@/types/container/response";
import { formatBytes } from "./detailShared";

/** 速率格式化：字节/秒 → 「x KB/s」 */
function formatRate(bytesPerSecond: number): string {
  return `${formatBytes(bytesPerSecond)}/s`;
}

export default function NetworkCell({ stat }: { stat?: DockerContainerStat }) {
  if (!stat) return <span style={{ color: "var(--text-2)" }}>-</span>;
  const detail = (
    <div style={{ fontSize: 12, lineHeight: 1.8 }}>
      <div>累计接收：{formatBytes(stat.net_rx_bytes)}</div>
      <div>累计发送：{formatBytes(stat.net_tx_bytes)}</div>
      <div>接收速率：{formatRate(stat.net_rx_rate)}</div>
      <div>发送速率：{formatRate(stat.net_tx_rate)}</div>
      <div style={{ color: "var(--text-2)", marginTop: 4 }}>
        累计值自容器启动；速率为最近两次采样的差分
      </div>
    </div>
  );
  return (
    <Tooltip title={detail} mouseEnterDelay={0.15}>
      <div style={{ fontSize: 12, lineHeight: 1.6, cursor: "default" }}>
        <div>
          累计 ↓{formatBytes(stat.net_rx_bytes)} ↑
          {formatBytes(stat.net_tx_bytes)}
        </div>
        <div>
          速率 ↓{formatRate(stat.net_rx_rate)} ↑{formatRate(stat.net_tx_rate)}
        </div>
      </div>
    </Tooltip>
  );
}
