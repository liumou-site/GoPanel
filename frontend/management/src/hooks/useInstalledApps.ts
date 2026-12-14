/**
 * 已安装应用列表数据逻辑：筛选（关键字 / 分类 / 类型 / 作者 / 运行状态 / 仅可升级）
 * + 排序 + 分页，筛选条件变化一律回到第 1 页重新拉取。
 *
 * 分类与作者下拉的可选值来自当前页数据（后端列表接口只返数据、不返分面统计），
 * 所以「换一页后下拉选项变了」是预期行为；不要为了凑全集再额外拉一次全量。
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { message } from "antd";
import { getStoreInstalled } from "@/api/storeInstalled";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import {
  INSTALLED_ALL_AUTHOR,
  INSTALLED_ALL_CATEGORY,
  INSTALLED_ALL_RUN_STATE,
  INSTALLED_ALL_TYPE,
  INSTALLED_FILTERS_INIT,
  type InstalledFilters,
  isInstalledFiltersDefault,
  toInstalledSortParam,
} from "@/views/Store/installedFilters";

/** 已安装列表默认单页条数（一行 4 个卡片，12 = 三行） */
export const INSTALLED_PAGE_SIZE = 12;

export function useInstalledApps(refreshKey: number) {
  const [rows, setRows] = useState<StoreInstalledItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(INSTALLED_PAGE_SIZE);
  const [total, setTotal] = useState(0);
  const [filters, setFilters] = useState<InstalledFilters>(
    INSTALLED_FILTERS_INIT,
  );
  /** 当前生效的请求序号：快速连点时只认最后一次响应，避免旧结果覆盖新结果 */
  const seq = useRef(0);

  const load = useCallback(
    async (p: number, ps: number, f: InstalledFilters) => {
      const current = ++seq.current;
      setLoading(true);
      try {
        const res = await getStoreInstalled({
          page: p,
          size: ps,
          keyword: f.keyword.trim() || undefined,
          cate: f.category === INSTALLED_ALL_CATEGORY ? undefined : f.category,
          type: f.appType === INSTALLED_ALL_TYPE ? undefined : f.appType,
          author: f.author === INSTALLED_ALL_AUTHOR ? undefined : f.author,
          run_state:
            f.runState === INSTALLED_ALL_RUN_STATE ? undefined : f.runState,
          upgradable: f.upgradableOnly ? true : undefined,
          sort: toInstalledSortParam(f.sort) || undefined,
        });
        if (current !== seq.current) return;
        setRows(res.items || []);
        setTotal(res.total || 0);
      } catch (err) {
        if (current !== seq.current) return;
        message.error(reportError(err, "加载已安装应用失败"));
      } finally {
        if (current === seq.current) setLoading(false);
      }
    },
    [],
  );

  /** 筛选变化：写状态并回到第 1 页重新拉取（分页必须重置，否则会停在越界页） */
  const applyFilters = useCallback(
    (patch: Partial<InstalledFilters>) => {
      setFilters((prev) => {
        const next = { ...prev, ...patch };
        setPage(1);
        load(1, pageSize, next);
        return next;
      });
    },
    [load, pageSize],
  );

  /** 清空全部筛选（回到初始状态） */
  const resetFilters = useCallback(() => {
    setFilters(INSTALLED_FILTERS_INIT);
    setPage(1);
    load(1, pageSize, INSTALLED_FILTERS_INIT);
  }, [load, pageSize]);

  /** 刷新当前条件（保留页码与筛选） */
  const refresh = useCallback(() => {
    load(page, pageSize, filters);
  }, [load, page, pageSize, filters]);

  /** 翻页 / 改每页条数 */
  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      load(p, ps, filters);
    },
    [load, filters],
  );

  // 安装 / 卸载后由页面递增 refreshKey 触发重载（保持当前筛选条件）
  useEffect(() => {
    load(1, pageSize, INSTALLED_FILTERS_INIT);
    setPage(1);
    setFilters(INSTALLED_FILTERS_INIT);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [refreshKey]);

  /** 分类与作者下拉的可选值：从当前页数据里汇总去重（后端不返分面统计） */
  const { categories, authors } = useMemo(() => {
    const categorySet = new Set<string>();
    const authorSet = new Set<string>();
    rows.forEach((row) => {
      if (row.category) categorySet.add(row.category);
      if (row.author) authorSet.add(row.author);
    });
    return {
      categories: [...categorySet].sort((a, b) => a.localeCompare(b)),
      authors: [...authorSet].sort((a, b) => a.localeCompare(b)),
    };
  }, [rows]);

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    filters,
    categories,
    authors,
    /** 当前是否处于「有筛选」状态（空态文案与清空按钮据此判断） */
    filtered: !isInstalledFiltersDefault(filters),
    applyFilters,
    resetFilters,
    refresh,
    changePage,
  };
}
