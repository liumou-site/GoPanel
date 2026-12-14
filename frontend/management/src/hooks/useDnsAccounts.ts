/**
 * DNS 账号列表数据逻辑：筛选 / 服务端分页 / 检测 / 删除
 *
 * 从页面组件抽出（页面只留表单与弹窗编排）：列表接口本身支持 page/size，
 * 这里按「筛选变化回第一页、删除后回退空页」的口径维护分页状态。
 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import {
  checkAllDNSAccounts,
  checkDNSAccount,
  deleteDNSAccount,
  getDNSAccountList,
} from "@/api/dns_account";
import type { DNSAccountItem } from "@/types/dns/account/response";
import { reportError } from "@/utils/error";

export function useDnsAccounts() {
  const [rows, setRows] = useState<DNSAccountItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [keyword, setKeyword] = useState("");
  const [enabled, setEnabled] = useState<string | undefined>();
  const [provider, setProvider] = useState<string | undefined>();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [checkingUuid, setCheckingUuid] = useState<string | null>(null);
  const [checkingAll, setCheckingAll] = useState(false);

  /** 加载某一页；返回总条数（删除后判断是否停在空页） */
  const load = useCallback(
    async (p = page, ps = pageSize): Promise<number> => {
      setLoading(true);
      try {
        const res = await getDNSAccountList({
          page: p,
          size: ps,
          keyword: keyword || undefined,
          enabled,
          provider,
        });
        setRows(res.items || []);
        setTotal(res.total || 0);
        return res.total || 0;
      } catch (err) {
        message.error(reportError(err, "加载 DNS 账号失败"));
        return 0;
      } finally {
        setLoading(false);
      }
    },
    [enabled, keyword, page, pageSize, provider],
  );

  // 筛选变化回到第一页（分页入参显式传，避免读到旧页码）
  useEffect(() => {
    setPage(1);
    void load(1, pageSize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [keyword, enabled, provider]);

  /** 重载当前页：数据变少导致超出末页时回退到最后一页 */
  const reload = useCallback(async () => {
    const count = await load(page, pageSize);
    const pages = Math.max(1, Math.ceil(count / pageSize));
    if (page > pages) {
      setPage(pages);
      await load(pages, pageSize);
    }
  }, [load, page, pageSize]);

  const search = useCallback(() => {
    setPage(1);
    void load(1, pageSize);
  }, [load, pageSize]);

  // 只改筛选状态：上面的 effect 会带着新条件回到第一页重新查询
  const reset = useCallback(() => {
    setKeyword("");
    setEnabled(undefined);
    setProvider(undefined);
  }, []);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      void load(p, ps);
    },
    [load],
  );

  const remove = useCallback(
    async (record: DNSAccountItem) => {
      try {
        await deleteDNSAccount(record.id);
        message.success("删除成功");
        await reload();
      } catch (err) {
        message.error(reportError(err, "删除失败"));
      }
    },
    [reload],
  );

  /** 检测单个账号连接（结果由后端回写，刷新列表即可看到状态与检测时间） */
  const check = useCallback(
    async (record: DNSAccountItem) => {
      setCheckingUuid(record.uuid);
      try {
        const res = await checkDNSAccount(record.uuid);
        if (res.ok) {
          message.success(
            `${record.provider_name} 连接成功（耗时 ${res.latency_ms} ms）`,
          );
        } else {
          message.error(res.message || "连接失败，请检查凭据");
        }
        await reload();
      } catch (err) {
        message.error(reportError(err, "检测失败"));
      } finally {
        setCheckingUuid(null);
      }
    },
    [reload],
  );

  /** 检测全部账号连接（逐个探测后批量回写状态） */
  const checkAll = useCallback(async () => {
    setCheckingAll(true);
    try {
      const res = await checkAllDNSAccounts();
      if (res.fail > 0) {
        message.warning(
          `检测完成：${res.total} 个账号，正常 ${res.ok} 个，异常 ${res.fail} 个`,
        );
      } else {
        message.success(`检测完成：${res.total} 个账号全部正常`);
      }
      await reload();
    } catch (err) {
      message.error(reportError(err, "全部检测失败"));
    } finally {
      setCheckingAll(false);
    }
  }, [reload]);

  return {
    rows,
    loading,
    keyword,
    setKeyword,
    enabled,
    setEnabled,
    provider,
    setProvider,
    page,
    pageSize,
    total,
    changePage,
    reload,
    search,
    reset,
    remove,
    check,
    checkAll,
    checkingUuid,
    checkingAll,
  };
}
