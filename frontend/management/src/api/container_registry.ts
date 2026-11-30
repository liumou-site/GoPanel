/** Docker 镜像仓库管理 API（列表 / 新增 / 编辑 / 删除 / 连通性检测） */

import { request } from "@/api/client";
import type {
  DockerRegistryCheckSettings,
  DockerRegistryInput,
  DockerRegistryItem,
} from "@/types/container/registry";

/** 镜像仓库列表（密码不回传，has_auth 标识是否已配置凭据） */
export function getDockerRegistries(): Promise<DockerRegistryItem[]> {
  return request<DockerRegistryItem[]>({
    url: "/manager/container/registry",
    method: "GET",
  });
}

/** 新增镜像仓库 */
export function createDockerRegistry(
  data: DockerRegistryInput,
): Promise<DockerRegistryItem> {
  return request<DockerRegistryItem>({
    url: "/manager/container/registry",
    method: "POST",
    data,
  });
}

/** 编辑镜像仓库（password 留空保持原密码不变） */
export function updateDockerRegistry(
  id: number,
  data: DockerRegistryInput,
): Promise<DockerRegistryItem> {
  return request<DockerRegistryItem>({
    url: "/manager/container/registry_update",
    method: "POST",
    data: { id, ...data },
  });
}

/** 删除镜像仓库 */
export function removeDockerRegistry(id: number): Promise<null> {
  return request<null>({
    url: "/manager/container/registry_remove",
    method: "POST",
    data: { id },
  });
}

/** 连通性检测（认证仓库走 daemon /auth，匿名仓库探测 /v2/；结果写回条目） */
export function checkDockerRegistry(id: number): Promise<DockerRegistryItem> {
  return request<DockerRegistryItem>({
    url: "/manager/container/registry_check",
    method: "POST",
    data: { id },
  });
}

/** 读取镜像仓库凭据后台定时检测设置 */
export function getDockerRegistryCheckSettings(): Promise<DockerRegistryCheckSettings> {
  return request<DockerRegistryCheckSettings>({
    url: "/manager/container/registry_check_settings",
    method: "GET",
  });
}

/** 保存镜像仓库凭据后台定时检测设置 */
export function saveDockerRegistryCheckSettings(data: {
  enabled: boolean;
  interval_minutes: number;
}): Promise<DockerRegistryCheckSettings> {
  return request<DockerRegistryCheckSettings>({
    url: "/manager/container/registry_check_settings",
    method: "PUT",
    data,
  });
}
