/** 镜像多选后的批量操作栏：目前只有「同步到其它引擎」。 */
import { Button, Space, Tooltip, Typography } from "antd";

interface Props {
  count: number;
  canSync: boolean;
  reason: string;
  onSync: () => void;
  onClear: () => void;
}

export default function ImagesBatchBar({
  count,
  canSync,
  reason,
  onSync,
  onClear,
}: Props) {
  if (count === 0) return null;
  return (
    <Space className="docker-filter-bar" wrap>
      <Typography.Text>已选择 {count} 个镜像</Typography.Text>
      <Tooltip title={canSync ? "同步到其它 Docker 兼容引擎" : reason}>
        <Button type="primary" onClick={onSync} disabled={!canSync}>
          同步
        </Button>
      </Tooltip>
      <Button onClick={onClear}>取消选择</Button>
    </Space>
  );
}
