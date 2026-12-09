/** 本机 Docker API 兼容引擎候选：仓库绑定、镜像同步、网络/卷归属共用同一口径。 */
import { useEffect, useState } from "react";
import { getContainerEngine } from "@/api/container_engine";
import type { EngineCandidate } from "@/types/manager/settings/container_engine";

export const DOCKER_IMAGE_KINDS = [
  "docker",
  "kiri",
  "podman",
  "nerdctl",
] as const;

/** 只统计存在、可连、未受限的 Docker 兼容端点；LXC 没有镜像/网络/卷语义。 */
export function isDockerCompatibleCandidate(
  candidate: EngineCandidate,
): boolean {
  return (
    (DOCKER_IMAGE_KINDS as readonly string[]).includes(candidate.kind) &&
    candidate.exists &&
    candidate.accessible &&
    !candidate.restricted_reason
  );
}

export function useDockerCompatibleEngines() {
  const [engines, setEngines] = useState<EngineCandidate[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let alive = true;
    getContainerEngine()
      .then((overview) => {
        if (alive) {
          setEngines(overview.engines.filter(isDockerCompatibleCandidate));
        }
      })
      .catch(() => {
        if (alive) setEngines([]);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, []);

  return {
    engines,
    loading,
    /** 仅在存在多个 Docker 兼容引擎时，跨引擎功能才需要显示。 */
    hasMultiple: engines.length > 1,
    targetsExcept: (endpoint?: string) =>
      engines.filter((engine) => engine.endpoint !== endpoint),
  };
}
