/** 操作日志数据逻辑：筛选查询（手动触发，不轮询 —— 审计是「查历史」而非「盯实时」） */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  cleanOperationLogs,
  getOperationLogMeta,
  getOperationLogs,
} from "@/api/operation_log";
import type {
  OperationLogItem,
  OperationLogMeta,
  OperationLogQuery,
} from "@/types/manager/settings/operation_log";
import { reportError } from "@/utils/error";

/** 默认每页条数 */
const PAGE_SIZE = 20;

export function useOperationLog() {
  const [rows, setRows] = useState<OperationLogItem[]>([]);
  const [meta, setMeta] = useState<OperationLogMeta | null>(null);
  const [query, setQuery] = useState<OperationLogQuery>({
    page: 1,
    size: PAGE_SIZE,
  });
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);

  /** 按当前 query 拉取列表 */
  const load = useCallback(async (q: OperationLogQuery) => {
    setLoading(true);
    try {
      const res = await getOperationLogs(q);
      setRows(res.list || []);
      setTotal(res.total || 0);
    } catch (err) {
      message.error(reportError(err, "加载失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load(query);
    // 只在 query 变化时重新拉取：筛选条件由 search/pagination 主动更新
  }, [load, query]);

  useEffect(() => {
    getOperationLogMeta()
      .then(setMeta)
      .catch(() => setMeta(null));
  }, []);

  /** 更新筛选条件（重置到第一页） */
  const search = useCallback((patch: OperationLogQuery) => {
    setQuery((prev) => ({ ...prev, ...patch, page: 1 }));
  }, []);

  /** 翻页 / 改每页条数 */
  const paginate = useCallback((page: number, size: number) => {
    setQuery((prev) => ({ ...prev, page, size }));
  }, []);

  /** 刷新当前页 */
  const reload = useCallback(() => load(query), [load, query]);

  /** 清理历史日志；all=true 清空 */
  const clean = useCallback(
    async (keepDays: number, all = false) => {
      try {
        const res = await cleanOperationLogs(keepDays, all);
        message.success(
          res.keepDays > 0
            ? `已清理 ${res.deleted} 条，保留最近 ${res.keepDays} 天`
            : `已清空 ${res.deleted} 条`,
        );
        reload();
      } catch (err) {
        message.error(reportError(err, "清理失败"));
      }
    },
    [reload],
  );

  return { rows, total, query, meta, loading, search, paginate, reload, clean };
}

/** 分类 → 中文名（meta 未就绪时退回内置文案） */
export function categoryLabel(
  value: string,
  meta: OperationLogMeta | null,
): string {
  return meta?.categories.find((o) => o.value === value)?.label || value || "-";
}

/** 动作 → 中文名 */
export function actionLabel(
  value: string,
  meta: OperationLogMeta | null,
): string {
  return meta?.actions.find((o) => o.value === value)?.label || value || "-";
}

/** 分类对应的标签色（一眼区分「谁进来了」「谁被拦了」） */
export function categoryColor(value: string): string {
  switch (value) {
    case "login":
      return "blue";
    case "block":
      return "red";
    default:
      return "default";
  }
}
