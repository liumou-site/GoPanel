/** 端口监控数据逻辑：列表 / 组合筛选 / 端口详情 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getPortDetail, getPortList, releasePort } from "@/api/port";
import type {
  ListeningPort,
  PortFirewallRule,
  PortListResult,
} from "@/types/port/response";
import { reportError } from "@/utils/error";

/** 端口列表筛选条件（多条件 AND 组合，空串 = 不限制） */
export interface PortFiltersValue {
  /** 协议：tcp / udp / 空 */
  protocol: string;
  /** 关键字：端口 / 地址 / 进程 / 路径 / 用户 */
  keyword: string;
  /** 暴露状态：exposed=对外暴露 / local=仅本机 / 空 */
  expose: string;
  /** 防火墙放行：ok / unprotected / allowed / denied / unknown / disabled / none / 空 */
  firewall: string;
  /** 进程所属用户；unowned=未关联进程 / 空 */
  user: string;
}

const EMPTY_FILTERS: PortFiltersValue = {
  protocol: "",
  keyword: "",
  expose: "",
  firewall: "",
  user: "",
};

/** 从端口行提取去重的运行用户（供用户筛选下拉） */
function usersOf(rows: ListeningPort[]): string[] {
  return Array.from(
    new Set(rows.map((r) => r.user).filter((u) => !!u && u.trim() !== "")),
  ).sort();
}

export function usePort() {
  const [data, setData] = useState<PortListResult | null>(null);
  const [rows, setRows] = useState<ListeningPort[]>([]);
  const [loading, setLoading] = useState(false);
  const [filters, setFilters] = useState<PortFiltersValue>(EMPTY_FILTERS);
  // 用户筛选下拉选项：历史加载中出现过的用户做并集，筛选后不缩水
  const [userOptions, setUserOptions] = useState<string[]>([]);
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ListeningPort | null>(null);
  const [detailRules, setDetailRules] = useState<PortFirewallRule[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);
  const [releasing, setReleasing] = useState(false);

  const load = useCallback(
    async (override?: Partial<PortFiltersValue>) => {
      const next = { ...filters, ...override };
      setLoading(true);
      try {
        const res = await getPortList({
          protocol: next.protocol || undefined,
          keyword: next.keyword || undefined,
          expose: next.expose || undefined,
          firewall: next.firewall || undefined,
          user: next.user || undefined,
        });
        setData(res);
        setRows(res.list || []);
        setUserOptions((prev) =>
          Array.from(new Set([...prev, ...usersOf(res.list || [])])).sort(),
        );
      } catch (err) {
        message.error(reportError(err, "加载端口列表失败"));
        setData(null);
        setRows([]);
      } finally {
        setLoading(false);
      }
    },
    [filters],
  );

  useEffect(() => {
    load();
    // 仅首屏加载一次，后续筛选由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** 更新筛选条件：immediate=true 时立即按新条件查询（Select 类控件即改即查） */
  const changeFilter = useCallback(
    (patch: Partial<PortFiltersValue>, immediate = true) => {
      setFilters((prev) => ({ ...prev, ...patch }));
      if (immediate) {
        load(patch);
      }
    },
    [load],
  );

  const openDetail = useCallback(async (record: ListeningPort) => {
    setDetailOpen(true);
    setDetail(record);
    setDetailRules([]);
    setDetailLoading(true);
    try {
      const res = await getPortDetail(record.port, record.protocol);
      setDetail(res.port);
      setDetailRules(res.rules || []);
    } catch (err) {
      message.error(reportError(err, "加载端口详情失败"));
    } finally {
      setDetailLoading(false);
    }
  }, []);

  /**
   * 一键放行当前详情里的端口：防火墙放宽后立刻重拉详情（刷新放行状态与
   * 命中的规则），再刷新列表，页面上的状态标签随之变绿。
   */
  const release = useCallback(async () => {
    if (!detail) return;
    setReleasing(true);
    try {
      const res = await releasePort(detail.port, detail.protocol);
      if (res.existed) {
        message.info(res.message || "该端口已在防火墙放行");
      } else {
        message.success(res.message || "已放行该端口");
      }
      const fresh = await getPortDetail(detail.port, detail.protocol);
      setDetail(fresh.port);
      setDetailRules(fresh.rules || []);
      await load();
    } catch (err) {
      message.error(reportError(err, "放行端口失败"));
    } finally {
      setReleasing(false);
    }
  }, [detail, load]);

  return {
    data,
    rows,
    loading,
    filters,
    userOptions,
    detailOpen,
    detail,
    detailRules,
    detailLoading,
    releasing,
    release,
    closeDetail: () => setDetailOpen(false),
    load,
    changeFilter,
    openDetail,
  };
}
