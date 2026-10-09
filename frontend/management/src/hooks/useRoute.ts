/** 系统路由管理数据逻辑：状态 / 路由表 / 策略路由 / 组合筛选 */

import { useCallback, useEffect, useMemo, useState } from "react";
import { message } from "antd";
import { getRouteList, getRoutePolicies, getRouteStatus } from "@/api/route";
import type {
  RoutePolicy,
  RouteRule,
  RouteStatus,
} from "@/types/route/response";
import { reportError } from "@/utils/error";

/** 路由表筛选条件（空串 = 不限制） */
export interface RouteFiltersValue {
  /** 地址族 ipv4 / ipv6 / 空 */
  family: string;
  /** 路由表 main / local / 自定义 / 空 */
  table: string;
  /** 是否只看面板可管理的路由 */
  managedOnly: boolean;
  /** 关键字：目标 / 网关 / 网卡 */
  keyword: string;
}

const EMPTY_FILTERS: RouteFiltersValue = {
  family: "",
  table: "",
  managedOnly: false,
  keyword: "",
};

/** 按条件过滤路由（多条件 AND） */
function filterRules(rows: RouteRule[], f: RouteFiltersValue): RouteRule[] {
  const keyword = f.keyword.trim().toLowerCase();
  return rows.filter((r) => {
    if (f.family && r.family !== f.family) return false;
    if (f.table && r.table !== f.table) return false;
    if (f.managedOnly && !r.managed) return false;
    if (keyword) {
      const haystack =
        `${r.destination} ${r.gateway} ${r.device}`.toLowerCase();
      if (!haystack.includes(keyword)) return false;
    }
    return true;
  });
}

export function useRoute() {
  const [status, setStatus] = useState<RouteStatus | null>(null);
  const [rules, setRules] = useState<RouteRule[]>([]);
  const [policies, setPolicies] = useState<RoutePolicy[]>([]);
  const [loading, setLoading] = useState(false);
  const [filters, setFilters] = useState<RouteFiltersValue>(EMPTY_FILTERS);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [st, list, pol] = await Promise.all([
        getRouteStatus(),
        getRouteList(),
        getRoutePolicies(),
      ]);
      setStatus(st);
      setRules(list.list || []);
      setPolicies(pol.list || []);
    } catch (err) {
      message.error(reportError(err, "加载路由信息失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  /** 表清单（供筛选下拉，含内核内置表） */
  const tables = useMemo(
    () => Array.from(new Set(rules.map((r) => r.table))).sort(),
    [rules],
  );

  const rows = useMemo(() => filterRules(rules, filters), [rules, filters]);

  /** 权限不足时禁止一切写操作（后端也会拒绝，前端先给出确定态） */
  const writable = !!status?.permission?.can_write;

  const changeFilter = useCallback((patch: Partial<RouteFiltersValue>) => {
    setFilters((prev) => ({ ...prev, ...patch }));
  }, []);

  return {
    status,
    rules,
    policies,
    rows,
    tables,
    loading,
    filters,
    writable,
    changeFilter,
    reload: load,
  };
}
