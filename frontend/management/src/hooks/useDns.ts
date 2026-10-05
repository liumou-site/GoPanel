/** DNS 解析记录数据逻辑：数据源选择 / 只读列表 / 筛选分页 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getDNSList, getDNSRecordDomains, getDNSSources } from "@/api/dns";
import type { DNSRecordItem, DNSRecordSource } from "@/types/dns/response";
import { reportError } from "@/utils/error";

export function useDnsRecords() {
  const [sources, setSources] = useState<DNSRecordSource[]>([]);
  const [sourceId, setSourceId] = useState("");
  const [domains, setDomains] = useState<string[]>([]);
  const [domain, setDomain] = useState("");
  const [rows, setRows] = useState<DNSRecordItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [total, setTotal] = useState(0);
  const [host, setHost] = useState("");
  const [type, setType] = useState("");

  /** 可查询的数据源（仅状态正常项）与当前选中源 */
  const available = sources.filter((s) => s.ok);
  const current = available.find((s) => s.id === sourceId) || null;

  // 首屏拉取数据源并选中第一个正常项
  useEffect(() => {
    getDNSSources()
      .then((res) => {
        const ok = (res.list || []).filter((s) => s.ok);
        setSources(res.list || []);
        setSourceId(ok[0]?.id || "");
      })
      .catch((err) => message.error(reportError(err, "加载数据源失败")));
  }, []);

  // 账号源：加载该账号在云厂商侧的域名列表并默认选中第一个
  useEffect(() => {
    if (!current || current.kind !== "account") {
      setDomains([]);
      setDomain("");
      return;
    }
    getDNSRecordDomains(current.id)
      .then((res) => {
        const list = res.domains || [];
        setDomains(list);
        setDomain(list[0] || "");
      })
      .catch((err) => {
        setDomains([]);
        setDomain("");
        message.error(reportError(err, "加载域名列表失败"));
      });
  }, [current]);

  const load = useCallback(
    async (
      p = page,
      ps = pageSize,
      h = host,
      t = type,
      src = current,
      dm = domain,
    ) => {
      if (!src || (src.kind === "account" && !dm)) {
        setRows([]);
        setTotal(0);
        return;
      }
      setLoading(true);
      try {
        const res = await getDNSList({
          source: src.kind,
          account: src.kind === "account" ? src.id : undefined,
          domain: src.kind === "account" ? dm : undefined,
          host: h || undefined,
          type: t || undefined,
          page: p,
          page_size: ps,
        });
        setRows(res.list || []);
        setTotal(res.total || 0);
      } catch (err) {
        message.error(reportError(err, "加载解析记录失败"));
      } finally {
        setLoading(false);
      }
    },
    [page, pageSize, host, type, current, domain],
  );

  // 数据源 / 域名切换时回到第一页并重新加载
  useEffect(() => {
    setPage(1);
    load(1, pageSize, host, type, current, domain);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [sourceId, domain]);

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

  return {
    // 数据源
    sources,
    available,
    sourceId,
    setSourceId,
    current,
    // 域名（账号源）
    domains,
    domain,
    setDomain,
    // 记录列表
    rows,
    loading,
    page,
    pageSize,
    total,
    host,
    type,
    setHost,
    setType,
    search,
    changePage,
    load,
  };
}
