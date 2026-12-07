/**
 * 容器资源 / 网络统计轮询：批量拉取 CPU、内存、累计流量与实时速率。
 * 单个请求最多 100 个容器，超出时自动分片；页面隐藏时暂停，避免无谓采样。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { getDockerContainerStats } from "@/api/container";
import type { DockerContainerStat } from "@/types/container/response";

/** 轮询间隔：Docker one-shot 采样本身约 1s，5s 足够给出稳定的实时速率 */
const POLL_MS = 5000;
/** 后端单次容器统计上限 */
const MAX_IDS_PER_REQUEST = 100;

function splitIDs(key: string): string[] {
  return key ? key.split(",").filter(Boolean) : [];
}

export function useContainerStats(ids: string[], enabled = true) {
  const key = ids.join(",");
  const [stats, setStats] = useState<Record<string, DockerContainerStat>>({});
  const inFlight = useRef(false);

  const load = useCallback(async () => {
    const list = splitIDs(key);
    if (!enabled || list.length === 0) {
      setStats({});
      return;
    }
    // 容器很多时上一轮可能还没跑完，跳过本轮避免请求堆积。
    if (inFlight.current) return;
    inFlight.current = true;
    try {
      const chunks: string[][] = [];
      for (let i = 0; i < list.length; i += MAX_IDS_PER_REQUEST) {
        chunks.push(list.slice(i, i + MAX_IDS_PER_REQUEST));
      }
      const lists = await Promise.all(
        chunks.map((chunk) => getDockerContainerStats(chunk)),
      );
      setStats(Object.fromEntries(lists.flat().map((s) => [s.id, s])));
    } catch {
      // 统计失败不阻塞容器列表；保留上一轮数据直到下一次成功
    } finally {
      inFlight.current = false;
    }
  }, [enabled, key]);

  useEffect(() => {
    let cancelled = false;
    const tick = () => {
      if (!cancelled && document.visibilityState !== "hidden") void load();
    };
    tick();
    const timer = window.setInterval(tick, POLL_MS);
    const onVisible = () => {
      if (document.visibilityState === "visible") void load();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [load]);

  return stats;
}
