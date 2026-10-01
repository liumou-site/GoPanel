/** IP 白名单列定义 */

import { Button, Popconfirm, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined } from "@ant-design/icons";
import type { IpWhitelistItem } from "@/types/manager/network/response";
import { formatDateTime } from "@/utils/format";

interface IpWhitelistColumnsOptions {
  onDelete: (record: IpWhitelistItem) => void; /** 删除回调（必填） */
}

export function IpWhitelistColumns({
  onDelete,
}: IpWhitelistColumnsOptions): ColumnsType<IpWhitelistItem> {
  return [
    { title: "ID", dataIndex: "id", width: 70 },
    {
      title: "IP地址",
      dataIndex: "ip",
      render: (v: string) => <Tag color="blue">{v}</Tag>,
    },
    { title: "备注", dataIndex: "remark", render: (v?: string) => v || "-" },
    {
      title: "创建时间",
      dataIndex: "created",
      width: 180,
      render: (v?: number) => formatDateTime((v || 0) * 1000),
    },
    {
      title: "操作",
      width: 90,
      render: (_, record) => (
        <Popconfirm
          title="确定删除该 IP 吗？"
          onConfirm={() => onDelete(record)}
        >
          <Button type="link" danger size="small" icon={<DeleteOutlined />}>
            删除
          </Button>
        </Popconfirm>
      ),
    },
  ];
}
