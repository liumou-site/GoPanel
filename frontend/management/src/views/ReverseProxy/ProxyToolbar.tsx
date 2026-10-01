/** 网站列表搜索工具栏（自 ReverseProxy/index.tsx 拆分） */
import { Button, Card, Input, Select, Space } from "antd";
import { SearchOutlined } from "@ant-design/icons";
import { siteTypeMap } from "./ProxyColumns";

/** 列表筛选条件（与 useProxy 保持一致：名称/域名模糊匹配，类型/状态精确匹配） */
export interface ProxyFilters {
  name: string; /** 代理名称模糊搜索关键字 */
  type?: string; /** 代理类型精确筛选（可选） */
  status?: string; /** 运行状态精确筛选（可选） */
  domain: string; /** 域名模糊搜索关键字 */
}

interface Props {
  filters: ProxyFilters; /** 当前筛选条件（必填） */
  onFiltersChange: (
    filters: ProxyFilters,
  ) => void; /** 筛选条件变更回调（必填） */
  onSearch: () => void; /** 点击搜索按钮回调（必填） */
  onReset: () => void; /** 点击重置按钮回调（必填） */
}

export default function ProxyToolbar({
  filters,
  onFiltersChange,
  onSearch,
  onReset,
}: Props) {
  return (
    <Card style={{ marginBottom: 16 }}>
      <Space wrap>
        <Input
          placeholder="按名称搜索"
          value={filters.name}
          onChange={(e) =>
            onFiltersChange({ ...filters, name: e.target.value })
          }
          onPressEnter={onSearch}
          style={{ width: 200 }}
          allowClear
        />
        <Input
          placeholder="按域名搜索"
          value={filters.domain}
          onChange={(e) =>
            onFiltersChange({ ...filters, domain: e.target.value })
          }
          onPressEnter={onSearch}
          style={{ width: 200 }}
          allowClear
        />
        <Select
          placeholder="网站类型"
          value={filters.type}
          onChange={(v) => onFiltersChange({ ...filters, type: v })}
          style={{ width: 140 }}
          allowClear
          options={Object.entries(siteTypeMap).map(([value, meta]) => ({
            value,
            label: meta.label,
          }))}
        />
        <Select
          placeholder="状态"
          value={filters.status}
          onChange={(v) => onFiltersChange({ ...filters, status: v })}
          style={{ width: 110 }}
          allowClear
          options={[
            { value: "enabled", label: "启用" },
            { value: "disabled", label: "禁用" },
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
