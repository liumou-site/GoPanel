/** 容器列表资源列：LXC 规格 + 实时使用率；其他引擎只显示使用率。 */
import { Tooltip } from "antd";
import type {
  DockerContainerItem,
  DockerContainerStat,
} from "@/types/container/response";
import { formatBytes } from "@/utils/format";
import UsageCell from "./UsageCell";

export default function ResourceSpecCell({
  row,
  stat,
}: {
  row: DockerContainerItem;
  stat?: DockerContainerStat;
}) {
  if (row.engine !== "lxc") return <UsageCell stat={stat} />;
  const cpu =
    row.cpu_cores && row.cpu_cores > 0 ? `${row.cpu_cores} 核` : "不限";
  const memory =
    row.memory_bytes && row.memory_bytes > 0
      ? formatBytes(row.memory_bytes)
      : "不限";
  const swap =
    row.memory_swap_bytes && row.memory_swap_bytes > 0
      ? formatBytes(row.memory_swap_bytes)
      : "不限";
  return (
    <Tooltip title={`CPU ${cpu} / 内存 ${memory} / Swap ${swap}`}>
      <div style={{ fontSize: 12, lineHeight: 1.6 }}>
        <div>
          CPU: {cpu} / 内存: {memory}
        </div>
        <UsageCell stat={stat} />
      </div>
    </Tooltip>
  );
}
