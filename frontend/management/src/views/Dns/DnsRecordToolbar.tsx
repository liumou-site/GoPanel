/** DNS 解析记录筛选栏：数据源 / 域名（账号源）/ 主机记录 / 类型 */

import { Button, Input, Select, Space } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import type {
  DNSRecordSource,
  DNSRecordSourceKind,
} from "@/types/dns/response";

/** 支持的 DNS 记录类型 */
const RECORD_TYPES = ["A", "AAAA", "CNAME", "MX", "TXT", "NS", "SRV", "PTR"];

interface DnsRecordToolbarProps {
  sources: DNSRecordSource[]; /** 可用数据源（仅状态正常项，必填） */
  sourceId: string; /** 当前选中的数据源 ID（必填） */
  onSourceChange: (id: string) => void; /** 数据源切换回调（必填） */
  domains: string[]; /** 云平台账号下的域名列表（账号源，必填） */
  domain: string; /** 当前选中域名（账号源，必填） */
  onDomainChange: (v: string) => void; /** 域名切换回调（必填） */
  sourceKind?: DNSRecordSourceKind; /** 当前源类型（账号源显示域名选择） */
  host: string; /** 主机记录搜索关键字（必填） */
  onHostChange: (value: string) => void; /** 主机记录输入变更回调（必填） */
  onTypeChange: (value: string) => void; /** 记录类型筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function DnsRecordToolbar({
  sources,
  sourceId,
  onSourceChange,
  domains,
  domain,
  onDomainChange,
  sourceKind,
  host,
  onHostChange,
  onTypeChange,
  onSearch,
  onRefresh,
}: DnsRecordToolbarProps) {
  return (
    <Space style={{ marginBottom: 16 }} wrap>
      <Select
        placeholder="数据源"
        style={{ width: 200 }}
        value={sourceId || undefined}
        onChange={onSourceChange}
        options={sources.map((s) => ({
          value: s.id,
          label: s.kind === "dnsgo" ? "dns-go" : `${s.name}（${s.provider}）`,
        }))}
      />
      {sourceKind === "account" && (
        <Select
          placeholder="选择域名"
          style={{ width: 200 }}
          value={domain || undefined}
          onChange={onDomainChange}
          showSearch
          optionFilterProp="value"
          options={domains.map((d) => ({ value: d, label: d }))}
        />
      )}
      <Input
        prefix={<SearchOutlined />}
        placeholder="按主机记录筛选（模糊）"
        value={host}
        onChange={(e) => onHostChange(e.target.value)}
        onPressEnter={onSearch}
        style={{ width: 220 }}
      />
      <Select
        placeholder="记录类型"
        allowClear
        style={{ width: 130 }}
        options={RECORD_TYPES.map((t) => ({ value: t, label: t }))}
        onChange={(v) => onTypeChange(v || "")}
      />
      <Button onClick={onSearch}>查询</Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
    </Space>
  );
}
