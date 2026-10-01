/** 上游列表筛选栏：名称 / 状态 / 在线状态 / 协议 / 后端节点 */

import { Button, Card, Input, Select, Space } from "antd";
import { SearchOutlined } from "@ant-design/icons";
import type { UpstreamFilters } from "@/hooks/useUpstream";

interface UpstreamToolbarProps {
  filters: UpstreamFilters; /** 当前筛选条件（必填） */
  onChange: (filters: UpstreamFilters) => void; /** 筛选条件变更回调（必填） */
  onSearch: () => void; /** 点击搜索按钮回调（必填） */
  onReset: () => void; /** 点击重置按钮回调（必填） */
}

export default function UpstreamToolbar({
  filters,
  onChange,
  onSearch,
  onReset,
}: UpstreamToolbarProps) {
  const set = (patch: Partial<UpstreamFilters>) =>
    onChange({ ...filters, ...patch });

  return (
    <Card style={{ marginBottom: 16 }}>
      <Space wrap>
        <Input
          placeholder="按名称搜索"
          value={filters.name}
          onChange={(e) => set({ name: e.target.value })}
          onPressEnter={onSearch}
          style={{ width: 180 }}
          allowClear
        />
        <Input
          placeholder="按后端节点搜索"
          value={filters.node}
          onChange={(e) => set({ node: e.target.value })}
          onPressEnter={onSearch}
          style={{ width: 180 }}
          allowClear
        />
        <Select
          placeholder="状态"
          value={filters.status}
          onChange={(v) => set({ status: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "enabled", label: "启用" },
            { value: "disabled", label: "禁用" },
          ]}
        />
        <Select
          placeholder="在线状态"
          value={filters.online}
          onChange={(v) => set({ online: v })}
          style={{ width: 120 }}
          allowClear
          options={[
            { value: "on", label: "在线" },
            { value: "off", label: "离线" },
          ]}
        />
        <Select
          placeholder="协议"
          value={filters.protocol}
          onChange={(v) => set({ protocol: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "http", label: "HTTP" },
            { value: "https", label: "HTTPS" },
            { value: "tcp", label: "TCP" },
          ]}
        />
        <Button type="primary" icon={<SearchOutlined />} onClick={onSearch}>
          搜索
        </Button>
        <Button onClick={onReset}>重置</Button>
      </Space>
    </Card>
  );
}
