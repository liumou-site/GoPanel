/** 容器引擎能力矩阵读取与判定 */
import { useCallback, useEffect, useMemo, useState } from "react";
import { getContainerEngineCapabilities } from "@/api/container_capabilities";
import type { ContainerEngineCapabilities } from "@/types/container/capabilities";

export function useContainerCapabilities(engine?: string, endpoint?: string) {
  const [caps, setCaps] = useState<ContainerEngineCapabilities | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const load = useCallback(
    async (nextEngine = engine, nextEndpoint = endpoint) => {
      setLoading(true);
      setError("");
      try {
        setCaps(
          await getContainerEngineCapabilities({
            engine: nextEngine || undefined,
            endpoint: nextEndpoint || undefined,
          }),
        );
      } catch (err) {
        setCaps(null);
        setError(err instanceof Error ? err.message : "读取引擎能力失败");
      } finally {
        setLoading(false);
      }
    },
    [engine, endpoint],
  );

  useEffect(() => {
    void load();
  }, [load]);

  const can = useCallback(
    (key: string) => {
      if (!caps) return true; // 旧后端 / 加载中：保持原行为，不误伤入口
      if (!caps.reachable) return false;
      return caps.features[key]?.enabled !== false;
    },
    [caps],
  );
  const reason = useCallback(
    (key: string) => caps?.features[key]?.reason ?? "",
    [caps],
  );

  return useMemo(
    () => ({ caps, loading, error, can, reason, reload: load }),
    [caps, loading, error, can, reason, load],
  );
}
