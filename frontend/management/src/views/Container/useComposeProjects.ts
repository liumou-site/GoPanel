/** 编排列表加载（引擎筛选 + 商店已安装应用并行取回），从 ComposeTab 拆出。 */
import { useCallback, useEffect, useState } from "react";
import { message } from "antd";
import { getDockerComposeProjects } from "@/api/container_compose";
import type { DockerComposeItem } from "@/types/container/response";
import type { StoreInstalledItem } from "@/types/store/response";
import { reportError } from "@/utils/error";
import { loadStoreInstalled } from "./composeStoreMatch";
import { ENGINE_LABELS } from "./engineFilterOptions";

/** 新建编排的目标引擎：优先当前选中项目的端点，其次引擎类型，最后默认引擎。 */
export function composeCreateTarget(
  current: DockerComposeItem | undefined,
  engine: string,
): { endpoint: string; label: string } {
  const labelOf = (kind: string) =>
    ENGINE_LABELS[kind as keyof typeof ENGINE_LABELS] || kind;
  if (current?.endpoint) {
    const owner = current.owner ? `（${current.owner}）` : "";
    return {
      endpoint: current.endpoint,
      label: `${labelOf(current.engine || "docker")}${owner}`,
    };
  }
  if (engine) {
    return {
      endpoint: "",
      label: `${labelOf(engine)}（该类型唯一的可连端点）`,
    };
  }
  return { endpoint: "", label: "默认引擎" };
}

export function useComposeProjects() {
  const [projects, setProjects] = useState<DockerComposeItem[]>([]);
  const [storeInstalled, setStoreInstalled] = useState<StoreInstalledItem[]>(
    [],
  );
  /** 引擎筛选：留空为全部引擎聚合 */
  const [engine, setEngine] = useState("");
  const [loading, setLoading] = useState(true);

  const loadProjects = useCallback(
    async (eng = engine): Promise<DockerComposeItem[]> => {
      setLoading(true);
      // 编排列表与商店已安装应用并行取回、同批 setState：避免「编排已渲染、
      // 商店列表还没到」的窗口里点删除误走默认分支而残留安装记录。
      const [composeRes, storeRes] = await Promise.allSettled([
        getDockerComposeProjects(eng),
        loadStoreInstalled(),
      ]);
      let data: DockerComposeItem[] = [];
      if (composeRes.status === "fulfilled") {
        data = composeRes.value ?? [];
        setProjects(data);
      } else {
        reportError(composeRes.reason, "加载编排项目");
        setProjects([]);
      }
      if (storeRes.status === "fulfilled") {
        setStoreInstalled(storeRes.value);
      } else {
        // 商店列表失败：降级为「全部走默认删除」，只提示不阻断编排列表与删除操作
        setStoreInstalled([]);
        message.error(
          reportError(
            storeRes.reason,
            "加载已安装应用失败，删除编排将按普通编排处理",
          ),
        );
      }
      setLoading(false);
      return data;
    },
    [engine],
  );

  useEffect(() => {
    loadProjects();
  }, [loadProjects]);

  return { projects, storeInstalled, engine, setEngine, loading, loadProjects };
}
