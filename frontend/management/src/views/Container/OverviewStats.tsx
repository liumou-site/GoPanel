/** Docker 概览统计条：引擎版本 / 容器 / 镜像 / 系统 */

import { Card, Space, Statistic } from "antd";
import type { DockerSystemInfo } from "@/types/container/response";

interface DockerInfoStatsProps {
  info: DockerSystemInfo | null; /** Docker 系统信息（必填，null 显示零值） */
}

export default function OverviewStats({ info }: DockerInfoStatsProps) {
  return (
    <Card size="small" className="docker-info-stats">
      <Space size="large" wrap>
        <Statistic title="引擎版本" value={info?.version || "-"} />
        <Statistic title="运行中容器" value={info?.containers_running ?? 0} />
        <Statistic title="已停止容器" value={info?.containers_stopped ?? 0} />
        <Statistic title="镜像数" value={info?.images ?? 0} />
        <Statistic
          title="系统"
          value={info ? `${info.os}/${info.arch}` : "-"}
        />
      </Space>
    </Card>
  );
}
