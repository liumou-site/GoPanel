/** 各挂载点磁盘使用率列表 */
import { Card, Empty, Progress } from "antd";
import type { DiskUsage } from "@/types/system/response";
import { formatPercent, formatSize, usageStatus } from "./duration";

interface Props {
  disks?: DiskUsage[]; /** 各挂载点磁盘使用信息数组（可选） */
  loading?: boolean; /** 加载中状态（可选） */
}

export default function DiskList({ disks, loading }: Props) {
  const list = disks ?? [];
  return (
    <Card
      title="磁盘使用率"
      size="small"
      loading={loading}
      extra={
        <span className="host-metric__extra">共 {list.length} 个挂载点</span>
      }
    >
      {list.length === 0 ? (
        <Empty
          description="未采集到磁盘信息"
          image={Empty.PRESENTED_IMAGE_SIMPLE}
        />
      ) : (
        list.map((disk) => (
          <div className="host-disk-row" key={`${disk.device}-${disk.mount}`}>
            <span
              className="host-disk-row__mount"
              title={`${disk.mount}（${disk.fstype || disk.device}）`}
            >
              {disk.mount}
            </span>
            <Progress
              className="host-disk-row__bar"
              percent={Math.min(100, disk.percent ?? 0)}
              status={usageStatus(disk.percent)}
              format={() => formatPercent(disk.percent)}
              size="small"
            />
            <span className="host-disk-row__text">
              {formatSize(disk.used)} / {formatSize(disk.total)}
            </span>
          </div>
        ))
      )}
    </Card>
  );
}
