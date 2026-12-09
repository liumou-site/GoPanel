/** 镜像跨引擎同步的页面状态：多选、目标选择、任务进度。 */
import { useMemo, useState } from "react";
import { message } from "antd";
import { syncDockerImages } from "@/api/container";
import { useBackgroundTask } from "@/hooks/useBackgroundTask";
import type { DockerImageItem } from "@/types/container/response";
import { reportError } from "@/utils/error";
import { useDockerCompatibleEngines } from "./useDockerCompatibleEngines";

/** 一次同步的源镜像集合与目标引擎。 */
export interface ImageSyncTarget {
  images: DockerImageItem[];
  fromEndpoint: string;
}

/** 有标签的镜像才能同步（无标签镜像按 ID 导出后目标无法引用）。 */
export const canSyncImage = (image: DockerImageItem) =>
  Boolean(image.tags?.length);

export function useImageSync(load: () => void) {
  const [selected, setSelected] = useState<DockerImageItem[]>([]);
  const [target, setTarget] = useState<ImageSyncTarget | null>(null);
  const task = useBackgroundTask(load);
  const { engines, hasMultiple, targetsExcept } = useDockerCompatibleEngines();

  const sameSource = useMemo(
    () =>
      selected.length > 0 &&
      selected.every(
        (item) => (item.endpoint ?? "") === (selected[0]?.endpoint ?? ""),
      ),
    [selected],
  );
  const allTagged = useMemo(
    () => selected.length > 0 && selected.every(canSyncImage),
    [selected],
  );

  const openFor = (images: DockerImageItem[]) => {
    if (images.length === 0) return;
    setTarget({
      images,
      fromEndpoint: images[0]?.endpoint ?? "",
    });
  };

  const submit = async (toEndpoint: string) => {
    if (!target) return;
    try {
      const refs = target.images.map((item) => item.tags?.[0] || item.id);
      const result = await syncDockerImages({
        images: refs,
        fromEndpoint: target.fromEndpoint,
        toEndpoint,
      });
      setTarget(null);
      setSelected([]);
      task.open(result.task_id, `同步镜像 [${refs.length} 个]`);
    } catch (err) {
      message.error(reportError(err, "创建镜像同步任务失败"));
    }
  };

  return {
    engines,
    hasMultiple,
    targetsExcept,
    selected,
    setSelected,
    sameSource,
    allTagged,
    target,
    openFor,
    close: () => setTarget(null),
    task,
    submit,
  };
}
