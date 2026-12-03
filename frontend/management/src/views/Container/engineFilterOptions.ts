/** 容器 / 镜像列表共用的引擎归属筛选项：只展示本机实际探测到的引擎。 */
import { useEffect, useState } from "react";
import { getContainerEngine } from "@/api/container_engine";
import type {
  ContainerEngineKind,
  EngineCandidate,
} from "@/types/manager/settings/container_engine";

export interface EngineFilterOption {
  value: string;
  label: string;
}

/** 引擎筛选项的固定顺序与显示名（接口按类型返回，不直接复用候选标签）。 */
export const ENGINE_LABELS: Record<ContainerEngineKind, string> = {
  docker: "Docker",
  kiri: "Kiri",
  podman: "Podman",
  nerdctl: "nerdctl",
  lxc: "LXC",
};

export const ENGINE_ORDER: ContainerEngineKind[] = [
  "docker",
  "kiri",
  "podman",
  "nerdctl",
  "lxc",
];

const ALL_OPTION: EngineFilterOption = { value: "", label: "全部引擎" };

/**
 * 根据本机探测结果生成筛选项：仅保留 exists 为 true 的引擎类型。
 * visible 非空时再与「默认显示引擎」取交集，避免配置后下拉仍出现不展示的引擎。
 * 镜像页不展示 LXC（LXC 镜像由独立页面处理）。
 */
export function buildEngineFilterOptions(
  candidates: EngineCandidate[],
  includeLxc: boolean,
  visible: ContainerEngineKind[] = [],
): EngineFilterOption[] {
  const present = new Set(
    candidates.filter((candidate) => candidate.exists).map((c) => c.kind),
  );
  const allowed = visible.length ? new Set(visible) : null;
  return [
    ALL_OPTION,
    ...ENGINE_ORDER.filter(
      (kind) =>
        present.has(kind) &&
        (includeLxc || kind !== "lxc") &&
        (!allowed || allowed.has(kind)),
    ).map((kind) => ({ value: kind, label: ENGINE_LABELS[kind] })),
  ];
}

/** 读取本机引擎候选并生成筛选下拉项；失败时只保留「全部引擎」，不虚构引擎。 */
export function useEngineFilterOptions(
  includeLxc = false,
): EngineFilterOption[] {
  const [options, setOptions] = useState<EngineFilterOption[]>([ALL_OPTION]);

  useEffect(() => {
    let alive = true;
    getContainerEngine()
      .then((overview) => {
        if (alive) {
          setOptions(
            buildEngineFilterOptions(
              overview.engines,
              includeLxc,
              overview.visible_engines ?? [],
            ),
          );
        }
      })
      .catch(() => {
        if (alive) setOptions([ALL_OPTION]);
      });
    return () => {
      alive = false;
    };
  }, [includeLxc]);

  return options;
}
