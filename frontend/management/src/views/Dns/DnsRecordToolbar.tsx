/** DNS 解析记录筛选栏：主机记录 / 类型 */

import { Button, Input, Select, Space } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";

/** 支持的 DNS 记录类型 */
const RECORD_TYPES = ["A", "AAAA", "CNAME", "MX", "TXT", "NS", "SRV", "PTR"];

interface DnsRecordToolbarProps {
  host: string; /** 主机记录搜索关键字（必填） */
  onHostChange: (value: string) => void; /** 主机记录输入变更回调（必填） */
  onTypeChange: (value: string) => void; /** 记录类型筛选变更回调（必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function DnsRecordToolbar({
  host,
  onHostChange,
  onTypeChange,
  onSearch,
  onRefresh,
}: DnsRecordToolbarProps) {
  return (
    <Space style={{ marginBottom: 16 }} wrap>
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
