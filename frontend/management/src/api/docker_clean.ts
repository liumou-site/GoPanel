/** Docker 镜像清理 API（候选查询 + 批量删除） */

import { request } from "@/api/client";
import type {
  DockerImageCleanItem,
  DockerImageCleanResult,
} from "@/types/docker/response";

/** 查询可清理镜像候选：mode 为 untagged（未标签）或 unused（未使用） */
export function getDockerImageCleanCandidates(mode: "untagged" | "unused") {
  return request<DockerImageCleanItem[]>({
    url: "/manager/docker/image_clean",
    method: "GET",
    params: { mode },
  });
}

/** 批量清理镜像 */
export function cleanDockerImages(ids: string[]) {
  return request<DockerImageCleanResult>({
    url: "/manager/docker/image_clean",
    method: "POST",
    data: { ids },
  });
}
