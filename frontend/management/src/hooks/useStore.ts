/** 应用商店数据逻辑：概览 / 应用列表（分类 / 版本类型 / 架构 / 作者 / 可升级筛选，分页） / 同步仓库 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getStoreApps, getStoreOverview, syncStoreRepo } from "@/api/store";
import type { StoreAppItem, StoreOverview } from "@/types/store/response";
import { ALL_CHANNEL } from "@/utils/storeChannel";
import { reportError } from "@/utils/error";

/** 全部分类的哨兵值（antd Select 不支持空字符串选项） */
export const ALL_CATEGORY = "__all__";

/** 全部作者的哨兵值（antd Select 不支持空字符串选项） */
export const ALL_AUTHOR = "__all_author__";

/** 全部类型的哨兵值（antd Select 不支持空字符串选项） */
export const ALL_TYPE = "__all_type__";

/** 应用市场默认单页条数（一行 5 个卡片，10 = 两行） */
export const DEFAULT_PAGE_SIZE = 10;

/** 默认排序（按名称，商店同步时的顺序） */
export const DEFAULT_SORT = "__default_sort__";

/** 按安装次数排序（数据来自统计端；未接统计端时后端按名称降级） */
export const SORT_INSTALLS = "installs";

/** 按更新时间排序（应用最后更新时间倒序，新的在前） */
export const SORT_UPDATED = "updated";

/** 排序选项（前端下拉与后端 sort 参数的唯一映射表；新增排序方式只改这里） */
export const SORT_OPTIONS = [
  { value: DEFAULT_SORT, label: "默认排序" },
  { value: SORT_INSTALLS, label: "按安装次数" },
  { value: SORT_UPDATED, label: "按更新时间" },
] as const;

/** 前端排序值 → 后端 sort 查询参数（默认排序不传参，走后端名称序） */
export function toSortParam(sort: string): string {
  return sort === DEFAULT_SORT ? "" : sort;
}

export function useStore() {
  const [overview, setOverview] = useState<StoreOverview | null>(null);
  const [rows, setRows] = useState<StoreAppItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [category, setCategory] = useState(ALL_CATEGORY);
  const [appType, setAppType] = useState(ALL_TYPE);
  const [channel, setChannel] = useState(ALL_CHANNEL);
  const [author, setAuthor] = useState(ALL_AUTHOR);
  /** 仅显示支持本机架构的应用（默认开启） */
  const [archOnly, setArchOnly] = useState(true);
  /** 仅显示可升级的应用（已安装且商店版本更新，默认关闭） */
  const [upgradableOnly, setUpgradableOnly] = useState(false);
  /** 排序方式：default = 按名称；installs = 按安装次数；updated = 按更新时间 */
  const [sortBy, setSortBy] = useState(DEFAULT_SORT);
  /** 当前页码（从 1 起，默认第一页） */
  const [page, setPage] = useState(1);
  /** 每页条数（默认 10） */
  const [pageSize, setPageSize] = useState(DEFAULT_PAGE_SIZE);
  /** 过滤后的应用总数（后端返回，供分页组件计算页数） */
  const [total, setTotal] = useState(0);
  const [installedRefresh, setInstalledRefresh] = useState(0);
  /** 面板所在主机架构（由概览接口带回） */
  const hostArch = overview?.arch || "";

  const loadApps = useCallback(
    async (
      kw = keyword,
      cate = category,
      typ = appType,
      chan = channel,
      onlyArch = archOnly,
      arch = hostArch,
      auth = author,
      upgrade = upgradableOnly,
      pageNo = page,
      size = pageSize,
      sort = sortBy,
    ) => {
      setLoading(true);
      try {
        const res = await getStoreApps({
          keyword: kw,
          cate: cate === ALL_CATEGORY ? "" : cate,
          type: typ === ALL_TYPE ? "" : typ,
          channel: chan === ALL_CHANNEL ? "" : chan,
          arch: onlyArch ? arch : "",
          author: auth === ALL_AUTHOR ? "" : auth,
          upgradable: upgrade ? true : undefined,
          sort: toSortParam(sort),
          page: pageNo,
          size,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
        setPage(pageNo);
        setPageSize(size);
      } catch (err) {
        message.error(reportError(err, "加载应用失败"));
      } finally {
        setLoading(false);
      }
    },
    [
      keyword,
      category,
      appType,
      channel,
      archOnly,
      hostArch,
      author,
      upgradableOnly,
      page,
      pageSize,
      sortBy,
    ],
  );

  const loadOverview = useCallback(async () => {
    try {
      const data = await getStoreOverview();
      setOverview(data);
      return data;
    } catch (err) {
      message.error(reportError(err, "加载商店概览失败"));
      return null;
    }
  }, []);

  /** 概览 / 应用列表（回到第一页）/ 已安装面板一起刷新 */
  const refreshAll = useCallback(() => {
    loadOverview();
    loadApps(
      keyword,
      category,
      appType,
      channel,
      archOnly,
      hostArch,
      author,
      upgradableOnly,
      1,
      pageSize,
      sortBy,
    );
    setInstalledRefresh((v) => v + 1);
  }, [
    archOnly,
    author,
    category,
    appType,
    channel,
    hostArch,
    keyword,
    loadApps,
    loadOverview,
    pageSize,
    sortBy,
    upgradableOnly,
  ]);

  useEffect(() => {
    // 首屏先取概览（拿到主机架构）再按架构筛选加载应用
    void (async () => {
      const data = await loadOverview();
      loadApps(
        "",
        ALL_CATEGORY,
        ALL_TYPE,
        ALL_CHANNEL,
        true,
        data?.arch || "",
        ALL_AUTHOR,
      );
    })();
    // 仅首屏加载一次，后续筛选/同步由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const sync = useCallback(async () => {
    setSyncing(true);
    try {
      const res = await syncStoreRepo();
      message.success(`同步完成，共 ${res.apps} 个应用`);
      const data = await loadOverview();
      loadApps(
        keyword,
        category,
        appType,
        channel,
        archOnly,
        data?.arch || hostArch,
        author,
        upgradableOnly,
        1,
        pageSize,
        sortBy,
      );
    } catch (err) {
      message.error(reportError(err, "同步商店失败"));
    } finally {
      setSyncing(false);
    }
  }, [
    archOnly,
    author,
    category,
    appType,
    channel,
    hostArch,
    keyword,
    loadApps,
    loadOverview,
    pageSize,
    sortBy,
    upgradableOnly,
  ]);

  return {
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
    upgradableOnly,
    sortBy,
    page,
    pageSize,
    total,
    hostArch,
    installedRefresh,
    setKeyword,
    setCategory,
    setAppType,
    setChannel,
    setAuthor,
    setArchOnly,
    setUpgradableOnly,
    setSortBy,
    loadApps,
    loadOverview,
    refreshAll,
    sync,
  };
}
