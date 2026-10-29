/** 宿主体检数据的加载与刷新（页面与卡片共用的取数逻辑） */

import { useCallback, useEffect, useState } from "react";
import { getSystemCheck, recheckSystem } from "@/api/system";
import type { SystemCheckReport } from "@/types/system/response";

interface SystemCheckState {
  report: SystemCheckReport | null;
  loading: boolean;
  /** 重新体检（忽略服务端缓存） */
  recheck: () => Promise<void>;
}

export function useSystemCheck(): SystemCheckState {
  const [report, setReport] = useState<SystemCheckReport | null>(null);
  const [loading, setLoading] = useState(true);

  const load = useCallback(async (force: boolean) => {
    setLoading(true);
    try {
      setReport(force ? await recheckSystem() : await getSystemCheck());
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load(false);
  }, [load]);

  const recheck = useCallback(() => load(true), [load]);

  return { report, loading, recheck };
}
