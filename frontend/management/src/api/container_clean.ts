/** Docker 镜像 / 网络 / 卷清理 API（候选查询 + 批量删除） */

import { request } from "@/api/client";
import type {
  DockerCleanTaskResult,
  DockerImageCleanItem,
  DockerInfraCleanItem,
  DockerInfraCleanKind,
} from "@/types/container/response";

/**
 * 查询可清理镜像候选：mode 为 untagged（未标签）或 unused（未使用）。
 * 候选的 size_bytes 是**独占大小**（删掉它就回收的部分）：镜像分层共存，
 * 按累计大小相加不是释放量（ISSUE #140）。
 */
export function getDockerImageCleanCandidates(mode: "untagged" | "unused") {
  return request<DockerImageCleanItem[]>({
    url: "/manager/container/image_clean",
    method: "GET",
    params: { mode },
  });
}

/**
 * 批量清理镜像（创建后台任务，返回 task_id 供进度弹窗 / 任务中心轮询）。
 * 清理耗时不可预期，故此请求不设超时，创建即返回。
 */
export function cleanDockerImages(ids: string[], mode?: "untagged" | "unused") {
  return request<DockerCleanTaskResult>({
    url: "/manager/container/image_clean",
    method: "POST",
    data: { ids, mode },
    timeout: 0,
  });
}

/** 查询可清理网络 / 卷候选：kind 为 network（未使用网络）或 volume（未使用卷） */
export function getDockerInfraCleanCandidates(
  kind: DockerInfraCleanKind,
): Promise<DockerInfraCleanItem[]> {
  return request<DockerInfraCleanItem[]>({
    url: "/manager/container/infra_clean",
    method: "GET",
    params: { kind },
  });
}

/**
 * 批量清理容器 / 网络 / 卷（创建后台任务，返回 task_id 供进度弹窗 / 任务中心轮询）。
 * 清理耗时不可预期，故此请求不设超时，创建即返回。
 */
export function cleanDockerInfra(
  kind: DockerInfraCleanKind,
  ids: string[],
): Promise<DockerCleanTaskResult> {
  return request<DockerCleanTaskResult>({
    url: "/manager/container/infra_clean",
    method: "POST",
    data: { kind, ids },
    timeout: 0,
  });
}
