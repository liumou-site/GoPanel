/**
 * 容器资源使用率单元格：两行百分比，悬浮弹出完整资源详情（CPU/内存明细 + 按需容器大小）。
 * 从 ComposeContainers.tsx 拆出（单文件 ≤ 300 行门禁，ISSUE #41）。
 */
import { useState } from "react";
import { Button, Tooltip, message } from "antd";
import { getDockerContainerSize } from "@/api/docker";
import type {
  DockerContainerSize,
  DockerContainerStat,
} from "@/types/docker/response";
import { reportError } from "@/utils/error";
import { formatBytes } from "./detailShared";

/** CPU 累计时间人性化（入参纳秒）：125 µs / 8.03 s / 3 min 5 s */
function fmtCpuNS(ns: number): string {
  if (ns <= 0) return "0";
  if (ns < 1e3) return `${ns} ns`;
  if (ns < 1e6) return `${(ns / 1e3).toFixed(ns < 1e5 ? 2 : 0)} µs`;
  if (ns < 1e9) return `${(ns / 1e6).toFixed(ns < 1e8 ? 2 : 0)} ms`;
  const s = ns / 1e9;
  if (s < 60) return `${s.toFixed(2)} s`;
  if (s < 3600) return `${Math.floor(s / 60)} min ${Math.round(s % 60)} s`;
  return `${(s / 3600).toFixed(2)} h`;
}

/** 资源使用率悬浮详情：CPU / 内存六格明细 + 按需获取容器大小（对齐 1Panel） */
function UsageDetail({ stat }: { stat: DockerContainerStat }) {
  const [size, setSize] = useState<DockerContainerSize | null>(null);
  const [sizeLoading, setSizeLoading] = useState(false);
  const fetchSize = async () => {
    setSizeLoading(true);
    try {
      setSize(await getDockerContainerSize(stat.id));
    } catch (e) {
      message.error(reportError(e, "获取容器大小失败"));
    } finally {
      setSizeLoading(false);
    }
  };
  const cells: { label: string; value: string }[] = [
    { label: "CPU 使用", value: fmtCpuNS(stat.cpu_total_usage) },
    { label: "CPU 总计", value: fmtCpuNS(stat.system_cpu) },
    { label: "核心数", value: String(stat.cores) },
    { label: "内存使用", value: formatBytes(stat.mem_usage) },
    { label: "缓存使用", value: formatBytes(stat.mem_cache) },
    { label: "内存限额", value: formatBytes(stat.mem_limit) },
  ];
  return (
    <div>
      <div className="container-usage-grid">
        {cells.map((c) => (
          <div key={c.label} className="container-usage-cell">
            <div className="container-usage-label">{c.label}</div>
            <div className="container-usage-value">{c.value}</div>
          </div>
        ))}
      </div>
      <div style={{ marginTop: 8, fontSize: 12 }}>
        {size ? (
          <span>
            可写层 {formatBytes(size.size_rw)} ／ 总计{" "}
            {formatBytes(size.size_rootfs)}
          </span>
        ) : (
          <Button
            type="link"
            size="small"
            style={{ padding: 0 }}
            loading={sizeLoading}
            onClick={fetchSize}
          >
            获取容器大小
          </Button>
        )}
      </div>
    </div>
  );
}

/** 资源使用率单元格：两行百分比，悬浮弹出完整资源详情 */
export default function UsageCell({ stat }: { stat?: DockerContainerStat }) {
  if (!stat) return <span style={{ color: "var(--text-2)" }}>-</span>;
  return (
    <Tooltip
      title={<UsageDetail stat={stat} />}
      overlayStyle={{ maxWidth: 460 }}
      overlayInnerStyle={{ padding: 12 }}
      mouseEnterDelay={0.15}
    >
      <div style={{ fontSize: 12, lineHeight: 1.6, cursor: "default" }}>
        <div>CPU: {stat.cpu.toFixed(2)}%</div>
        <div>内存: {stat.mem.toFixed(2)}%</div>
      </div>
    </Tooltip>
  );
}
