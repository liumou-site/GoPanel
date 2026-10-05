/** DNS 解析记录列定义（只读：无编辑入口） */

import { Tag, Tooltip, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DNSRecordItem } from "@/types/dns/response";

/** 状态文案：启用类绿色，其余中性（暂停 / 未知） */
function statusTag(v?: string) {
  const s = v || "";
  if (s === "启用" || s === "active" || s === "ENABLE" || s === "ACTIVE") {
    return <Tag color="green">启用</Tag>;
  }
  if (!s) {
    return <Tag>-</Tag>;
  }
  return <Tag>{s === "暂停" || s === "PAUSE" ? "暂停" : s}</Tag>;
}

export function DnsRecordColumns(): ColumnsType<DNSRecordItem> {
  return [
    {
      title: "主机记录",
      dataIndex: "host",
      width: 160,
      render: (v: string, r) => (
        <Tooltip title={r.full_domain || r.domain}>
          <Typography.Text strong>{v}</Typography.Text>
        </Tooltip>
      ),
    },
    {
      title: "类型",
      dataIndex: "type",
      width: 90,
      render: (v: string) => <Tag>{v}</Tag>,
    },
    {
      title: "记录值",
      dataIndex: "value",
      ellipsis: true,
      render: (v: string) => (
        <Typography.Text copyable={{ text: v }} ellipsis>
          {v}
        </Typography.Text>
      ),
    },
    { title: "TTL", dataIndex: "ttl", width: 90 },
    { title: "状态", dataIndex: "status", width: 90, render: statusTag },
    {
      title: "备注",
      dataIndex: "remark",
      width: 160,
      ellipsis: true,
      render: (v?: string) => v || "-",
    },
  ];
}
