/** 端口监控筛选栏：协议 / 暴露 / 防火墙放行 / 用户 / 关键字 组合筛选 */

import { Button, Input, Select } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import type { PortFiltersValue } from "@/hooks/usePort";

/** 用户筛选的固定选项：未关联到进程的监听端口 */
const UNOWNED_USER = { value: "unowned", label: "（无进程）" };

interface PortFiltersProps {
  value: PortFiltersValue; /** 当前筛选条件（必填） */
  userOptions: string[]; /** 用户筛选下拉选项（来自已加载数据，必填） */
  loading: boolean; /** 加载中状态（必填） */
  onFilterChange: (
    patch: Partial<PortFiltersValue>,
  ) => void; /** Select 类条件变更回调（即改即查，必填） */
  onKeywordChange: (
    value: string,
  ) => void; /** 关键字输入变更回调（点查询后生效，必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function PortFilters({
  value,
  userOptions,
  loading,
  onFilterChange,
  onKeywordChange,
  onSearch,
  onRefresh,
}: PortFiltersProps) {
  return (
    <div className="pm-filter-bar">
      <Select
        value={value.protocol}
        style={{ width: 110 }}
        onChange={(v) => onFilterChange({ protocol: v })}
        options={[
          { value: "", label: "全部协议" },
          { value: "tcp", label: "TCP" },
          { value: "udp", label: "UDP" },
        ]}
      />
      <Select
        value={value.expose}
        style={{ width: 130 }}
        onChange={(v) => onFilterChange({ expose: v })}
        options={[
          { value: "", label: "全部暴露面" },
          { value: "exposed", label: "对外暴露" },
          { value: "local", label: "仅本机" },
        ]}
      />
      <Select
        value={value.firewall}
        style={{ width: 150 }}
        onChange={(v) => onFilterChange({ firewall: v })}
        options={[
          { value: "", label: "全部放行状态" },
          { value: "ok", label: "已放行" },
          { value: "unprotected", label: "未放行" },
          { value: "denied", label: "明确拒绝" },
          { value: "unknown", label: "无匹配规则" },
          { value: "disabled", label: "防火墙未启用" },
          { value: "none", label: "未检测到防火墙" },
        ]}
      />
      <Select
        showSearch
        value={value.user}
        style={{ width: 140 }}
        placeholder="运行用户"
        optionFilterProp="label"
        onChange={(v) => onFilterChange({ user: v })}
        options={[
          UNOWNED_USER,
          { value: "", label: "全部用户" },
          ...userOptions.map((u) => ({ value: u, label: u })),
        ]}
      />
      <Input
        placeholder="按端口 / 地址 / 进程 / 路径过滤"
        style={{ width: 240 }}
        value={value.keyword}
        allowClear
        onChange={(e) => onKeywordChange(e.target.value)}
        onPressEnter={onSearch}
      />
      <Button icon={<SearchOutlined />} onClick={onSearch}>
        查询
      </Button>
      <Button icon={<ReloadOutlined />} onClick={onRefresh} loading={loading}>
        刷新
      </Button>
    </div>
  );
}
