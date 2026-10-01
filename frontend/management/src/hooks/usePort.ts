/** 端口监控数据逻辑：列表 / 筛选 / 端口详情 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getPortDetail, getPortList } from "@/api/port";
import type {
  ListeningPort,
  PortFirewallRule,
  PortListResult,
} from "@/types/port/response";
import { reportError } from "@/utils/error";

export function usePort() {
  const [data, setData] = useState<PortListResult | null>(null);
  const [rows, setRows] = useState<ListeningPort[]>([]);
  const [loading, setLoading] = useState(false);
  const [protocol, setProtocol] = useState("");
  const [keyword, setKeyword] = useState("");
  const [detailOpen, setDetailOpen] = useState(false);
  const [detail, setDetail] = useState<ListeningPort | null>(null);
  const [detailRules, setDetailRules] = useState<PortFirewallRule[]>([]);
  const [detailLoading, setDetailLoading] = useState(false);

  const load = useCallback(
    async (proto = protocol, kw = keyword) => {
      setLoading(true);
      try {
        const res = await getPortList({
          protocol: proto || undefined,
          keyword: kw || undefined,
        });
        setData(res);
        setRows(res.list || []);
      } catch (err) {
        message.error(reportError(err, "加载端口列表失败"));
        setData(null);
        setRows([]);
      } finally {
        setLoading(false);
      }
    },
    [protocol, keyword],
  );

  useEffect(() => {
    load("", "");
    // 仅首屏加载一次，后续筛选由交互显式触发
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  /** 切换协议并立即按新条件查询 */
  const changeProtocol = useCallback(
    (value: string) => {
      setProtocol(value);
      load(value, keyword);
    },
    [keyword, load],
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

  return {
    data,
    rows,
    loading,
    protocol,
    keyword,
    setKeyword,
    detailOpen,
    detail,
    detailRules,
    detailLoading,
    closeDetail: () => setDetailOpen(false),
    load,
    changeProtocol,
    openDetail,
  };
}
