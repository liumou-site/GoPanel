/**
 * 站点数据表
 *
 * 统一展示从 NGINX / OpenResty / Caddy 配置中解析出的站点：
 * 域名、监听端口、站点根目录、反向代理后端、来源文件。
 */

import { Space, Table } from "antd";
import type { ColumnsType } from "antd/es/table";
import type { ServiceSite } from "@/types/services/response";

interface ServiceSitesProps {
  /** 站点列表（必填） */
  sites: ServiceSite[];
}

/** 渲染字符串列表（每项一行等宽字体），空值显示占位 */
function renderValues(list: string[]) {
  const items = list ?? [];
  if (items.length === 0) {
    return <span style={{ color: "var(--motrix-text-muted)" }}>-</span>;
  }
  return (
    <Space direction="vertical" size={2}>
      {items.map((value) => (
        <code key={value}>{value}</code>
      ))}
    </Space>
  );
}

/** 站点列定义 */
const siteColumns: ColumnsType<ServiceSite> = [
  { title: "域名", dataIndex: "domains", render: renderValues },
  {
    title: "监听端口",
    dataIndex: "listen",
    width: 100,
    render: renderValues,
  },
  { title: "站点根目录", dataIndex: "roots", render: renderValues },
  { title: "代理后端", dataIndex: "upstreams", render: renderValues },
  {
    title: "来源文件",
    dataIndex: "source",
    width: 240,
    render: (value: string) => (
      <code style={{ fontSize: 12 }}>{value || "-"}</code>
    ),
  },
];

/** 站点行唯一键（来源 + 域名组合） */
function siteRowKey(site: ServiceSite) {
  return `${site.source}-${(site.domains ?? []).join(",")}`;
}

export default function ServiceSites({ sites }: ServiceSitesProps) {
  const list = sites ?? [];
  return (
    <Table<ServiceSite>
      rowKey={siteRowKey}
      size="small"
      columns={siteColumns}
      dataSource={list}
      pagination={list.length > 10 ? { pageSize: 10 } : false}
    />
  );
}
