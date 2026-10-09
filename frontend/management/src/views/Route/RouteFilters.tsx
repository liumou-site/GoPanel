/** 路由表筛选栏：地址族 / 表 / 只看可管理 / 关键字 */
import { Button, Checkbox, Input, Select, Space } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import type { RouteFiltersValue } from "@/hooks/useRoute";

interface Props {
  value: RouteFiltersValue; /** 当前筛选条件 */
  tables: string[]; /** 可选表清单 */
  loading: boolean; /** 加载中 */
  onChange: (patch: Partial<RouteFiltersValue>) => void; /** 条件变更 */
  onRefresh: () => void; /** 刷新 */
}

export default function RouteFilters({
  value,
  tables,
  loading,
  onChange,
  onRefresh,
}: Props) {
  return (
    <Space wrap className="rt-filter-bar">
      <Select
        value={value.family || ""}
        style={{ width: 110 }}
        onChange={(v) => onChange({ family: v })}
        options={[
          { value: "", label: "全部地址族" },
          { value: "ipv4", label: "IPv4" },
          { value: "ipv6", label: "IPv6" },
        ]}
      />
      <Select
        value={value.table || ""}
        style={{ width: 140 }}
        onChange={(v) => onChange({ table: v })}
        options={[
          { value: "", label: "全部表" },
          ...tables.map((t) => ({ value: t, label: t })),
        ]}
      />
      <Checkbox
        checked={value.managedOnly}
        onChange={(e) => onChange({ managedOnly: e.target.checked })}
      >
        只看可管理
      </Checkbox>
      <Input
        allowClear
        value={value.keyword}
        placeholder="目标 / 网关 / 网卡"
        prefix={<SearchOutlined />}
        style={{ width: 220 }}
        onChange={(e) => onChange({ keyword: e.target.value })}
      />
      <Button icon={<ReloadOutlined />} loading={loading} onClick={onRefresh}>
        刷新
      </Button>
    </Space>
  );
}
