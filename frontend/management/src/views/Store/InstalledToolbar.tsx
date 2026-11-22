/** 已安装应用的筛选栏：关键字 + 分类 / 类型 / 运行状态 / 作者 + 仅可升级 + 排序 + 刷新 */
import { Button, Input, Select, Space, Switch, Tooltip } from "antd";
import { ClearOutlined, ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import type { InstalledFilters } from "./installedFilters";
import {
  INSTALLED_ALL_AUTHOR,
  INSTALLED_ALL_CATEGORY,
  INSTALLED_ALL_RUN_STATE,
  INSTALLED_ALL_TYPE,
  INSTALLED_RUN_STATE_OPTIONS,
  INSTALLED_SORT_OPTIONS,
  INSTALLED_TYPE_OPTIONS,
} from "./installedFilters";
import "./store.css";

interface Props {
  filters: InstalledFilters; /** 当前筛选状态（必填） */
  categories: string[]; /** 分类可选值（必填） */
  authors: string[]; /** 作者可选值（必填） */
  filtered: boolean; /** 是否处于筛选状态（决定「清空筛选」是否可用，必填） */
  onFilterChange: (
    patch: Partial<InstalledFilters>,
  ) => void; /** 单项筛选变更（必填） */
  onReset: () => void; /** 清空全部筛选（必填） */
  onRefresh: () => void; /** 刷新（必填） */
  onCheckUpdates: () => void; /** 主动检测全部应用更新（必填） */
  checkingUpdates: boolean; /** 是否正在检测更新（必填） */
}

export default function InstalledToolbar({
  filters,
  categories,
  authors,
  filtered,
  onFilterChange,
  onReset,
  onRefresh,
  onCheckUpdates,
  checkingUpdates,
}: Props) {
  return (
    <div className="store-toolbar">
      <Input.Search
        allowClear
        placeholder="搜索应用名称 / 标识 / 简介 / 作者"
        style={{ width: 260 }}
        value={filters.keyword}
        onChange={(e) => onFilterChange({ keyword: e.target.value })}
        onSearch={(value) => onFilterChange({ keyword: value })}
      />
      <Select
        style={{ width: 150 }}
        value={filters.category}
        onChange={(value) => onFilterChange({ category: value })}
        options={[
          { value: INSTALLED_ALL_CATEGORY, label: "全部分类" },
          ...categories.map((c) => ({ value: c, label: c })),
        ]}
      />
      <Select
        style={{ width: 140 }}
        value={filters.appType}
        onChange={(value) => onFilterChange({ appType: value })}
        options={[
          { value: INSTALLED_ALL_TYPE, label: "全部类型" },
          ...INSTALLED_TYPE_OPTIONS.map((item) => ({
            value: item.value,
            label: item.label,
          })),
        ]}
      />
      <Tooltip title="按容器 / 服务的实时运行状态筛选；启动中与不健康归入运行中">
        <Select
          style={{ width: 140 }}
          value={filters.runState}
          onChange={(value) => onFilterChange({ runState: value })}
          options={[
            { value: INSTALLED_ALL_RUN_STATE, label: "全部状态" },
            ...INSTALLED_RUN_STATE_OPTIONS.map((item) => ({
              value: item.value,
              label: item.label,
            })),
          ]}
        />
      </Tooltip>
      <Select
        style={{ width: 160 }}
        value={filters.author}
        onChange={(value) => onFilterChange({ author: value })}
        showSearch={{ optionFilterProp: "label" }}
        options={[
          { value: INSTALLED_ALL_AUTHOR, label: "全部作者" },
          ...authors.map((a) => ({ value: a, label: a })),
        ]}
      />
      <Tooltip title="只显示商店版本新于已安装版本的应用">
        <Space size={6}>
          <Switch
            size="small"
            checked={filters.upgradableOnly}
            onChange={(value) => onFilterChange({ upgradableOnly: value })}
          />
          <span>仅可升级</span>
        </Space>
      </Tooltip>
      <Select
        style={{ width: 150 }}
        value={filters.sort}
        onChange={(value) => onFilterChange({ sort: value })}
        options={[...INSTALLED_SORT_OPTIONS]}
      />
      <Button icon={<ClearOutlined />} disabled={!filtered} onClick={onReset}>
        清空筛选
      </Button>
      <Tooltip title="只检测已安装应用：绕过缓存重新探测实际版本与镜像更新，不扫描商店仓库">
        <Button
          icon={<SyncOutlined />}
          loading={checkingUpdates}
          onClick={onCheckUpdates}
        >
          检查更新
        </Button>
      </Tooltip>
      <Button icon={<ReloadOutlined />} onClick={onRefresh}>
        刷新
      </Button>
    </div>
  );
}
