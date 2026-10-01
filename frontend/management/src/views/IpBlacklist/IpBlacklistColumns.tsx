/** IP 黑名单列定义 */

import { Button, Popconfirm, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { UnlockOutlined } from "@ant-design/icons";
import type { IpBlacklistItem } from "@/types/manager/network/response";
import { formatDateTime } from "@/utils/format";
import { remainingText } from "@/hooks/useIpBlacklist";

interface IpBlacklistColumnsOptions {
  onUnlock: (ip: string) => void; /** 解锁指定 IP 回调（必填） */
}

export function IpBlacklistColumns({
  onUnlock,
}: IpBlacklistColumnsOptions): ColumnsType<IpBlacklistItem> {
  return [
    {
      title: "IP地址",
      dataIndex: "ip",
      render: (v: string) => <Tag color="red">{v}</Tag>,
    },
    { title: "失败次数", dataIndex: "failures", width: 100 },
    {
      title: "解除时间",
      dataIndex: "lockedUntil",
      width: 180,
      render: (v: number) => formatDateTime(v * 1000),
    },
    {
      title: "剩余",
      dataIndex: "remaining",
      width: 110,
      render: (v: number) => remainingText(v),
    },
    {
      title: "操作",
      width: 100,
      render: (_, record) => (
        <Popconfirm
          title={`确定解锁 ${record.ip} 吗？`}
          onConfirm={() => onUnlock(record.ip)}
        >
          <Button type="link" size="small" icon={<UnlockOutlined />}>
            解锁
          </Button>
        </Popconfirm>
      ),
    },
  ];
}
