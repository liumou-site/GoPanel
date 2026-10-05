/** 定时任务筛选栏：来源类型 / 执行用户 / 启用状态 / 关键字 组合筛选 */

import { Button, Input, Select, Space } from "antd";
import { ReloadOutlined, SearchOutlined } from "@ant-design/icons";

/** 定时任务筛选条件（空串 / undefined = 不限制） */
export interface CronFiltersValue {
  /** 来源类型：user / system / cron_d */
  type?: string;
  /** 执行用户精确匹配 */
  user?: string;
  /** 状态：true=已启用 / false=已禁用 */
  enabled?: string;
  /** 关键字：命令 / 备注 / 调度表达式 / 来源文件 */
  keyword?: string;
}

interface CronFiltersProps {
  value: CronFiltersValue; /** 当前筛选条件（必填） */
  userOptions: string[]; /** 执行用户下拉选项（来自已加载数据，必填） */
  loading: boolean; /** 加载中状态（必填） */
  onFilterChange: (
    patch: CronFiltersValue,
  ) => void; /** Select 类条件变更回调（即改即查，必填） */
  onKeywordChange: (
    value: string,
  ) => void; /** 关键字输入变更回调（点查询后生效，必填） */
  onSearch: () => void; /** 点击查询按钮回调（必填） */
  onRefresh: () => void; /** 点击刷新按钮回调（必填） */
}

export default function CronFilters({
  value,
  userOptions,
  loading,
  onFilterChange,
  onKeywordChange,
  onSearch,
  onRefresh,
}: CronFiltersProps) {
  return (
    <Space wrap style={{ marginBottom: 12 }}>
      <Select
        value={value.type || ""}
        style={{ width: 130 }}
        onChange={(v) => onFilterChange({ type: v || undefined })}
        options={[
          { value: "", label: "全部来源" },
          { value: "user", label: "用户 crontab" },
          { value: "system", label: "/etc/crontab" },
          { value: "cron_d", label: "/etc/cron.d" },
        ]}
      />
      <Select
        showSearch
        value={value.user || ""}
        style={{ width: 140 }}
        optionFilterProp="label"
        onChange={(v) => onFilterChange({ user: v || undefined })}
        options={[
          { value: "", label: "全部用户" },
          ...userOptions.map((u) => ({ value: u, label: u })),
        ]}
      />
      <Select
        value={value.enabled || ""}
        style={{ width: 110 }}
        onChange={(v) => onFilterChange({ enabled: v || undefined })}
        options={[
          { value: "", label: "全部状态" },
          { value: "true", label: "已启用" },
          { value: "false", label: "已禁用" },
        ]}
      />
      <Input
        placeholder="按命令 / 备注 / 调度过滤"
        style={{ width: 240 }}
        value={value.keyword || ""}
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
    </Space>
  );
}
