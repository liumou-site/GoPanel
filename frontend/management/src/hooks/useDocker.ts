/** Docker 系统信息：引擎版本 / 容器与镜像统计 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getDockerInfo } from "@/api/docker";
import type { DockerSystemInfo } from "@/types/docker/response";
import { reportError } from "@/utils/error";

/**
 * Docker 系统信息加载（概览页用）。
 *
 * 失败时保留 error 状态供 UI 区分「真的是 0」和「请求失败」，
 * 不再像旧实现那样静默置 null 导致整页显示误导性的全 0。
 */
export function useDockerInfo() {
  const [info, setInfo] = useState<DockerSystemInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(false);
    try {
      setInfo(await getDockerInfo());
    } catch (err) {
      setError(true);
      message.error(reportError(err, "获取 Docker 概览失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  return { info, loading, error, refresh: load };
}
