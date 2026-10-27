/** 应用市场标签页：搜索 + 分类/版本类型/架构/作者/可升级筛选 + 同步，卡片网格展示应用（分页） */

import {
  Button,
  Empty,
  Input,
  Pagination,
  Select,
  Space,
  Spin,
  Switch,
  Tooltip,
} from "antd";
import { ReloadOutlined, SyncOutlined } from "@ant-design/icons";
import type { StoreAppItem, StoreOverview } from "@/types/store/response";
import {
  ALL_AUTHOR,
  ALL_CATEGORY,
  ALL_TYPE,
  DEFAULT_SORT,
} from "@/hooks/useStore";
import { ALL_CHANNEL, STORE_CHANNELS } from "@/utils/storeChannel";
import AppCard from "./AppCard";
import "./store.css";

interface StoreMarketProps {
  overview: StoreOverview | null; /** 商店概览统计数据（必填） */
  rows: StoreAppItem[]; /** 应用列表数据（必填） */
  loading: boolean; /** 加载中状态（必填） */
  syncing: boolean; /** 同步仓库中状态（必填） */
  keyword: string; /** 搜索关键字（必填） */
  category: string; /** 选中的分类筛选（必填） */
  appType: string; /** 选中的应用类型筛选（docker / binary，必填） */
  channel: string; /** 选中的版本类型筛选（必填） */
  author: string; /** 选中的作者筛选（必填） */
  archOnly: boolean; /** 是否仅显示本机架构（必填） */
  hostArch: string; /** 主机架构标识（必填） */
  upgradableOnly: boolean; /** 是否仅显示可升级应用（必填） */
  sortBy: string; /** 排序方式（DEFAULT_SORT = 按名称；installs = 按安装次数，必填） */
  page: number; /** 当前页码（从 1 起，必填） */
  pageSize: number; /** 每页条数（必填） */
  total: number; /** 过滤后的应用总数（必填） */
  onKeywordChange: (value: string) => void; /** 关键字变更回调（必填） */
  onCategoryChange: (value: string) => void; /** 分类筛选变更回调（必填） */
  onTypeChange: (value: string) => void; /** 应用类型筛选变更回调（必填） */
  onChannelChange: (value: string) => void; /** 版本类型筛选变更回调（必填） */
  onAuthorChange: (value: string) => void; /** 作者筛选变更回调（必填） */
  onArchOnlyChange: (value: boolean) => void; /** 架构筛选切换回调（必填） */
  onUpgradableChange: (
    value: boolean,
  ) => void; /** 可升级筛选切换回调（必填） */
  onSortChange: (value: string) => void; /** 排序方式切换回调（必填） */
  onSearch: (keyword: string, category: string) => void; /** 搜索回调（必填） */
  onSync: () => void; /** 同步仓库回调（必填） */
  onRefresh: () => void; /** 刷新回调（必填） */
  onPageChange: (
    page: number,
    pageSize: number,
  ) => void; /** 翻页回调（必填） */
  onOpenApp: (app: StoreAppItem) => void; /** 打开应用详情回调（必填） */
}

export default function StoreMarket({
  overview,
  rows,
  loading,
  syncing,
  keyword,
  category,
  appType,
  channel,
  author,
  archOnly,
  hostArch,
  upgradableOnly,
  sortBy,
  page,
  pageSize,
  total,
  onKeywordChange,
  onCategoryChange,
  onTypeChange,
  onChannelChange,
  onAuthorChange,
  onArchOnlyChange,
  onUpgradableChange,
  onSortChange,
  onSearch,
  onSync,
  onRefresh,
  onPageChange,
  onOpenApp,
}: StoreMarketProps) {
  const categories = Object.keys(overview?.categories || {});
  // 作者下拉按应用数量降序，便于常用的作者排在前面
  const authors = Object.keys(overview?.authors || {}).sort(
    (a, b) => (overview?.authors[b] || 0) - (overview?.authors[a] || 0),
  );

  return (
    <>
      <div className="store-toolbar">
        <Input.Search
          allowClear
          placeholder="搜索应用名称 / 标识 / 标签"
          style={{ width: 260 }}
          value={keyword}
          onChange={(e) => onKeywordChange(e.target.value)}
          onSearch={(value) => onSearch(value, category)}
        />
        <Select
          style={{ width: 150 }}
          value={category}
          onChange={(value) => onCategoryChange(value)}
          options={[
            { value: ALL_CATEGORY, label: "全部分类" },
            ...categories.map((c) => ({ value: c, label: c })),
          ]}
        />
        <Select
          style={{ width: 140 }}
          value={appType}
          onChange={(value) => onTypeChange(value)}
          options={[
            { value: ALL_TYPE, label: "全部类型" },
            { value: "docker", label: "容器应用" },
            { value: "binary", label: "二进制应用" },
          ]}
        />
        <Select
          style={{ width: 140 }}
          value={channel}
          onChange={(value) => onChannelChange(value)}
          options={[
            { value: ALL_CHANNEL, label: "全部版本类型" },
            ...STORE_CHANNELS.map((item) => ({
              value: item.value,
              label: item.label,
            })),
          ]}
        />
        <Select
          style={{ width: 160 }}
          value={author}
          onChange={(value) => onAuthorChange(value)}
          showSearch
          optionFilterProp="label"
          options={[
            { value: ALL_AUTHOR, label: "全部作者" },
            ...authors.map((a) => ({
              value: a,
              label: `${a}（${overview?.authors[a] || 0}）`,
            })),
          ]}
        />
        <Tooltip
          title={
            hostArch
              ? `当前主机架构 ${hostArch}；关闭后显示全部应用`
              : "正在读取主机架构"
          }
        >
          <Space size={6}>
            <Switch
              size="small"
              checked={archOnly}
              disabled={!hostArch}
              onChange={onArchOnlyChange}
            />
            <span>仅支持本机架构</span>
          </Space>
        </Tooltip>
        <Select
          style={{ width: 120 }}
          value={upgradableOnly ? "upgradable" : "all"}
          onChange={(value) => onUpgradableChange(value === "upgradable")}
          options={[
            { value: "all", label: "全部应用" },
            { value: "upgradable", label: "仅可升级" },
          ]}
        />
        <Tooltip title="按全网安装次数排序（数据来自安装统计服务；未接统计端时按名称排序）">
          <Select
            style={{ width: 150 }}
            value={sortBy}
            onChange={onSortChange}
            options={[
              { value: DEFAULT_SORT, label: "默认排序" },
              { value: "installs", label: "按安装次数" },
            ]}
          />
        </Tooltip>
        <Button icon={<SyncOutlined />} loading={syncing} onClick={onSync}>
          同步仓库
        </Button>
        <Button icon={<ReloadOutlined />} onClick={onRefresh}>
          刷新
        </Button>
      </div>
      <Spin spinning={loading}>
        {rows.length === 0 ? (
          <Empty description="暂无应用，可先在「仓库源」中添加商店仓库地址" />
        ) : (
          <div className="store-app-grid">
            {rows.map((app) => (
              <AppCard
                key={`${app.repo_key}-${app.ident}`}
                app={app}
                onDetail={onOpenApp}
                onInstall={onOpenApp}
              />
            ))}
          </div>
        )}
      </Spin>
      <div className="store-pager">
        <Pagination
          size="small"
          current={page}
          pageSize={pageSize}
          total={total}
          showSizeChanger
          pageSizeOptions={[10, 20, 50, 100]}
          showTotal={(t) => `共 ${t} 个应用`}
          onChange={onPageChange}
        />
      </div>
    </>
  );
}
