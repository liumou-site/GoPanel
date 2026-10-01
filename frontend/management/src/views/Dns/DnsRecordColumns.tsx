/** DNS 解析记录列定义 */

import { Button, Tag } from "antd";
import type { ColumnsType } from "antd/es/table";
import { EditOutlined } from "@ant-design/icons";
import type { DNSRecord } from "@/types/dns/response";
import { formatDateTime } from "@/utils/format";

interface DnsRecordColumnsOptions {
  onEdit: (record: DNSRecord) => void; /** 编辑记录回调（必填） */
}

export function DnsRecordColumns({
  onEdit,
}: DnsRecordColumnsOptions): ColumnsType<DNSRecord> {
  return [
    { title: "完整域名", dataIndex: "full_domain", key: "full_domain" },
    {
      title: "类型",
      dataIndex: "type",
      key: "type",
      render: (v: string) => <Tag>{v}</Tag>,
    },
    { title: "记录值", dataIndex: "value", key: "value", ellipsis: true },
    { title: "TTL", dataIndex: "ttl", key: "ttl" },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      render: (v: string) =>
        v === "active" ? <Tag color="green">启用</Tag> : <Tag>停用</Tag>,
    },
    {
      title: "更新时间",
      dataIndex: "updated_at",
      key: "updated_at",
      render: (v: number) => (v ? formatDateTime(v * 1000) : "-"),
    },
    {
      title: "操作",
      key: "actions",
      render: (_, r) => (
        <Button size="small" icon={<EditOutlined />} onClick={() => onEdit(r)}>
          编辑
        </Button>
      ),
    },
  ];
}
