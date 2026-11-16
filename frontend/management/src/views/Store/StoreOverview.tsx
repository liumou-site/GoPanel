/** 应用商店概览统计条：仓库源 / 可用应用 / 已安装 / 同步异常 */

import { Card, Space, Statistic } from "antd";
import type { StoreOverview } from "@/types/store/response";
import { useStatusColors } from "@/hooks/useStatusColors";

interface StoreOverviewStatsProps {
  overview: StoreOverview | null; /** 商店概览统计数据（必填，null 显示零值） */
}

export default function StoreOverviewStats({
  overview,
}: StoreOverviewStatsProps) {
  const { errorText } = useStatusColors();
  return (
    <Card size="small" style={{ marginBottom: 12 }}>
      <Space size="large" wrap>
        <Statistic title="仓库源" value={overview?.repos ?? 0} />
        <Statistic title="可用应用" value={overview?.apps ?? 0} />
        <Statistic title="已安装" value={overview?.installed ?? 0} />
        <Statistic
          title="同步异常"
          value={overview?.sync_errors ?? 0}
          styles={{
            content:
              overview && overview.sync_errors > 0 ? { color: errorText } : {},
          }}
        />
      </Space>
    </Card>
  );
}
