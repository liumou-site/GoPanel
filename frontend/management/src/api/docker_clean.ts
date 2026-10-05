/** Docker 镜像 / 网络 / 卷清理 API（候选查询 + 批量删除） */

import { request } from "@/api/client";
import type {
  DockerImageCleanItem,
  DockerImageCleanResult,
  DockerInfraCleanItem,
  DockerInfraCleanKind,
  DockerInfraCleanResult,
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

/** 查询可清理网络 / 卷候选：kind 为 network（未使用网络）或 volume（未使用卷） */
export function getDockerInfraCleanCandidates(
  kind: DockerInfraCleanKind,
): Promise<DockerInfraCleanItem[]> {
  return request<DockerInfraCleanItem[]>({
    url: "/manager/docker/infra_clean",
    method: "GET",
    params: { kind },
  });
}

/** 批量清理网络 / 卷 */
export function cleanDockerInfra(
  kind: DockerInfraCleanKind,
  ids: string[],
): Promise<DockerInfraCleanResult> {
  return request<DockerInfraCleanResult>({
    url: "/manager/docker/infra_clean",
    method: "POST",
    data: { kind, ids },
  });
}
