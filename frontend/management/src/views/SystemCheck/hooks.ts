/** 宿主体检数据的加载与刷新（页面与卡片共用的取数逻辑） */

import { useCallback, useEffect, useState } from "react";
import {
  getSystemCheck,
  getSystemCheckNodes,
  recheckSystem,
} from "@/api/system";
import type {
  SystemCheckNodeSummary,
  SystemCheckReport,
} from "@/types/system/response";

interface SystemCheckState {
  report: SystemCheckReport | null;
  /** 多节点总览（单机部署时只有本机一行） */
  nodes: SystemCheckNodeSummary | null;
  loading: boolean;
  /** 重新体检（忽略服务端缓存） */
  recheck: () => Promise<void>;
}

export function useSystemCheck(): SystemCheckState {
  const [report, setReport] = useState<SystemCheckReport | null>(null);
  const [nodes, setNodes] = useState<SystemCheckNodeSummary | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async (force: boolean) => {
    setLoading(true);
    try {
      // 两个请求并发：本机报告决定明细表，总览决定横向比较，互不依赖
      const [local, summary] = await Promise.all([
        force ? recheckSystem() : getSystemCheck(),
        getSystemCheckNodes(),
      ]);
      setReport(local);
      setNodes(summary);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  const recheck = useCallback(() => load(true), [load]);

  return { report, nodes, loading, recheck };
}
