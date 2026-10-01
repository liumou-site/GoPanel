/** DNS 解析记录数据逻辑：列表 / 筛选 / 单条记录更新 / dns-go 联动状态 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { editDNS, getDNSConfig, getDNSList } from "@/api/dns";
import type { DNSRecord } from "@/types/dns/response";
import { reportError } from "@/utils/error";

export function useDnsRecords() {
  const [rows, setRows] = useState<DNSRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [host, setHost] = useState("");
  const [type, setType] = useState("");
  const [configured, setConfigured] = useState<boolean | null>(null);

  const load = useCallback(
    async (p = page, ps = pageSize, h = host, t = type) => {
      setLoading(true);
      try {
        const res = await getDNSList({
          page: p,
          page_size: ps,
          host: h,
          type: t,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载解析记录失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, host, type],
  );

  useEffect(() => {
    getDNSConfig()
      .then((cfg) => setConfigured(cfg.configured))
      .catch(() => setConfigured(false));
    load(1, 20, "", "");
    // 仅首屏加载一次，后续筛选/分页由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const search = useCallback(() => {
    setPage(1);
    load(1, pageSize, host, type);
  }, [load, pageSize, host, type]);

  const changePage = useCallback(
    (p: number, ps: number) => {
      setPage(p);
      setPageSize(ps);
      load(p, ps, host, type);
    },
    [load, host, type],
  );

  /** 更新单条记录（值 / TTL） */
  const update = useCallback(
    async (record: DNSRecord, value: string, ttl: number) => {
      await editDNS(record.id, {
        domain_id: record.domain_id,
        host: record.host,
        type: record.type,
        value,
        ttl,
        status: record.status,
        remark: record.remark,
      });
      message.success("更新成功");
      load();
    },
    [load],
  );

  return {
    rows,
    loading,
    page,
    pageSize,
    total,
    host,
    type,
    configured,
    setHost,
    setType,
    search,
    changePage,
    load,
    update,
  };
}
