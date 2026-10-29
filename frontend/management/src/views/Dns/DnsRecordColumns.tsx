/** DNS 解析记录列定义（只读：无编辑入口） */

import { Tag, Typography } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { DNSRecordItem } from "@/types/dns/response";

/** 完整域名：优先后端 full_domain，缺省时按同一规则用 host + domain 兜底 */
function fullDomainOf(r: DNSRecordItem): string {
  if (r.full_domain) {
    return r.full_domain;
  }
  const domain = (r.domain || "").toLowerCase();
  if (!domain) {
    return "";
  }
  const host = (r.host || "").toLowerCase();
  if (!host || host === "@") {
    return domain;
  }
  return host === domain || host.endsWith(`.${domain}`)
    ? host
    : `${host}.${domain}`;
}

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
      render: (v: string) => <Typography.Text strong>{v}</Typography.Text>,
    },
    {
      title: "完整域名",
      dataIndex: "full_domain",
      width: 220,
      ellipsis: true,
      render: (_: string | undefined, r) => {
        const full = fullDomainOf(r);
        return full ? (
          <Typography.Text copyable={{ text: full }} ellipsis>
            {full}
          </Typography.Text>
        ) : (
          "-"
        );
      },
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
