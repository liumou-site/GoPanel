/** Docker 系统信息：引擎版本 / 容器与镜像统计 */

import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getDockerInfo, refreshDockerInfo } from "@/api/container";
import type { DockerSystemInfo } from "@/types/container/response";
import { reportError } from "@/utils/error";

/** 概览页停留期间读取缓存的轮询间隔（后端缓存每 60 秒刷新一次） */
const CACHE_POLL_INTERVAL = 60_000;

/**
 * Docker 系统信息加载（概览页用）。
 *
 * GET 只读后端内存缓存；页面停留期间每分钟静默重读一次，避免用户一直看到旧值。
 * 「刷新」按钮走 POST 显式触发一次采集。失败时保留 error 状态供 UI 区分
 * 「真的是 0」和「请求失败」。
 */
export function useDockerInfo() {
  const [info, setInfo] = useState<DockerSystemInfo | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState(false);

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    if (!silent) setError(false);
    try {
      setInfo(await getDockerInfo());
    } catch (err) {
      if (!silent) {
        setError(true);
        message.error(reportError(err, "获取 Docker 概览失败"));
      } else {
        console.error("[GoPanel] 轮询 Docker 概览失败", err);
      }
    } finally {
      if (!silent) setLoading(false);
    }
  }, []);

  const refresh = useCallback(async () => {
    setLoading(true);
    setError(false);
    try {
      setInfo(await refreshDockerInfo());
    } catch (err) {
      setError(true);
      message.error(reportError(err, "刷新 Docker 概览失败"));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    const timer = window.setInterval(
      () => void load(true),
      CACHE_POLL_INTERVAL,
    );
    return () => window.clearInterval(timer);
  }, [load]);

  return { info, loading, error, refresh };
}
