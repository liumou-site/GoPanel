/** IP 黑名单工具栏：刷新 + 全部解锁 */

import { Button, Popconfirm, Space } from "antd";
import { ReloadOutlined } from "@ant-design/icons";

interface IpBlacklistToolbarProps {
  loading: boolean; /** 加载中状态（必填） */
  count: number; /** 黑名单 IP 总数（必填） */
  onReload: () => void; /** 刷新列表回调（必填） */
  onUnlockAll: () => void; /** 全部解锁回调（必填） */
}

export default function IpBlacklistToolbar({
  loading,
  count,
  onReload,
  onUnlockAll,
}: IpBlacklistToolbarProps) {
  return (
    <Space style={{ marginBottom: 16 }}>
      <Button icon={<ReloadOutlined />} onClick={onReload} loading={loading}>
        刷新
      </Button>
      <Popconfirm title="确定解锁全部黑名单 IP 吗？" onConfirm={onUnlockAll}>
        <Button danger disabled={count === 0}>
          全部解锁
        </Button>
      </Popconfirm>
    </Space>
  );
}
