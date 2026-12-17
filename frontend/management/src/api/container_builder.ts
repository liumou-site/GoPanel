/** Docker Buildx 构建器管理 API */

import { request } from "@/api/client";
import type {
  DockerBuilder,
  DockerBuilderCreateInput,
  DockerBuilderCreateResult,
  DockerBuilderPruneResult,
} from "@/types/container/builder";

/** 构建器列表 */
export function getDockerBuilders() {
  return request<DockerBuilder[]>({
    url: "/manager/container/builders",
    method: "GET",
    timeout: 60000,
  });
}

/** 创建构建器（bootstrap 可能拉取 BuildKit 镜像，放宽超时） */
export function createDockerBuilder(input: DockerBuilderCreateInput) {
  return request<DockerBuilderCreateResult>({
    url: "/manager/container/builder_create",
    method: "POST",
    data: input,
    timeout: 600000,
  });
}

/** 将指定构建器设为当前构建器 */
export function useDockerBuilder(name: string) {
  return request<{ action: string; name: string }>({
    url: "/manager/container/builder_use",
    method: "POST",
    data: { name },
    timeout: 120000,
  });
}

/** 启动构建器 */
export function bootstrapDockerBuilder(name: string) {
  return request<{ action: string; name: string }>({
    url: "/manager/container/builder_bootstrap",
    method: "POST",
    data: { name },
    timeout: 600000,
  });
}

/** 停止构建器 */
export function stopDockerBuilder(name: string) {
  return request<{ action: string; name: string }>({
    url: "/manager/container/builder_stop",
    method: "POST",
    data: { name },
    timeout: 120000,
  });
}

/** 清理指定构建器的构建缓存 */
export function pruneDockerBuilder(name: string) {
  return request<DockerBuilderPruneResult>({
    url: "/manager/container/builder_prune",
    method: "POST",
    data: { name },
    timeout: 600000,
  });
}

/** 删除构建器 */
export function removeDockerBuilder(name: string) {
  return request<{ action: string; name: string }>({
    url: "/manager/container/builder_remove",
    method: "POST",
    data: { name },
    timeout: 120000,
  });
}
