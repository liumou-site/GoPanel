/** Docker 镜像仓库管理 API（列表 / 新增 / 编辑 / 删除 / 连接测试 / 检测） */

import { request } from "@/api/client";
import type {
  DockerRegistryCheckSettings,
  DockerRegistryInput,
  DockerRegistryItem,
  DockerRegistryPage,
  DockerRegistryTestInput,
  DockerRegistryTestResult,
} from "@/types/container/registry";

/** 镜像仓库分页列表（密码不回传，has_auth 标识是否已配置凭据） */
export function getDockerRegistries(params: {
  page?: number;
  page_size?: number;
}): Promise<DockerRegistryPage> {
  return request<DockerRegistryPage>({
    url: "/manager/container/registry",
    method: "GET",
    params,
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

/** 测试未保存（或编辑中）仓库的网络访问与登录认证，不写数据库 */
export function testDockerRegistry(
  data: DockerRegistryTestInput,
): Promise<DockerRegistryTestResult> {
  return request<DockerRegistryTestResult>({
    url: "/manager/container/registry_test",
    method: "POST",
    data,
  });
}

/** 连接检测（分别检测网络访问与登录，结果写回条目） */
export function checkDockerRegistry(id: number): Promise<DockerRegistryItem> {
  return request<DockerRegistryItem>({
    url: "/manager/container/registry_check",
    method: "POST",
    data: { id },
  });
}

/** 读取镜像仓库连接定时检测设置 */
export function getDockerRegistryCheckSettings(): Promise<DockerRegistryCheckSettings> {
  return request<DockerRegistryCheckSettings>({
    url: "/manager/container/registry_check_settings",
    method: "GET",
  });
}

/** 保存镜像仓库连接定时检测设置 */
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
