/** 容器管理 — LXC 专属镜像 API：镜像加速站、缓存/本地镜像、拉取、上传与从镜像创建容器。 */

import { request } from "@/api/client";
import type {
  LXCCreateContainerOptions,
  LXCCreateTaskStart,
  LXCPreflightResult,
  LXCMirrorCheckResult,
  LXCMirrorSettings,
  LXCImageEntry,
  LXCPullImageOptions,
  LXCIndexQuery,
  LXCIndexResponse,
  LXCIndexSyncResult,
  LXCStorageSettings,
} from "@/types/container/lxc_image";

/** 读取 LXC 镜像源设置与国内高校预置列表 */
export function getLXCMirror() {
  return request<LXCMirrorSettings>({
    url: "/manager/container/lxc_mirror",
    method: "GET",
  });
}

/** 保存 LXC 镜像源 */
export function saveLXCMirror(mirror: string) {
  return request<LXCMirrorSettings>({
    url: "/manager/container/lxc_mirror",
    method: "PUT",
    data: { mirror },
  });
}

/** 读取当前默认 LXC 容器磁盘保存路径 */
export function getLXCStorage() {
  return request<LXCStorageSettings>({
    url: "/manager/container/lxc_storage",
    method: "GET",
  });
}

/** 检测 LXC 镜像站（拉取 index-system 并统计镜像数量） */
export function checkLXCMirror(mirror: string) {
  return request<LXCMirrorCheckResult>({
    url: "/manager/container/lxc_mirror_check",
    method: "POST",
    data: { mirror },
  });
}

/** 列出 LXC 远程缓存镜像与本地导入镜像；refresh=true 强制重扫磁盘 */
export function getLXCImages(refresh = false) {
  return request<LXCImageEntry[]>({
    url: "/manager/container/lxc_images",
    method: "GET",
    params: refresh ? { refresh: 1 } : undefined,
  });
}

/** 查询本地 LXC 镜像索引（关键字 / 发行版 / 架构 / 变体 + 分页） */
export function getLXCImageIndex(params: LXCIndexQuery) {
  return request<LXCIndexResponse>({
    url: "/manager/container/lxc_image_index",
    method: "GET",
    params,
  });
}

/** 从镜像站同步全量镜像索引到本地（留空镜像站则用当前设置） */
export function syncLXCImageIndex(mirror?: string) {
  return request<LXCIndexSyncResult>({
    url: "/manager/container/lxc_image_index_sync",
    method: "POST",
    data: { mirror: mirror || "" },
  });
}

/** 从镜像站拉取 LXC 镜像（创建后台任务，过程输出见任务日志） */
export function pullLXCImage(data: LXCPullImageOptions) {
  return request<{ task_id: string }>({
    url: "/manager/container/lxc_image_pull",
    method: "POST",
    data,
  });
}

/** 上传 rootfs 归档为本地 LXC 镜像（local/<name>） */
export function uploadLXCImage(file: File, name: string) {
  const form = new FormData();
  form.append("file", file);
  if (name.trim()) form.append("name", name.trim());
  return request<LXCImageEntry>({
    url: "/manager/container/lxc_image_import",
    method: "POST",
    data: form,
  });
}

/** 删除 LXC 缓存镜像或本地镜像 */
export function removeLXCImage(id: string) {
  return request<{ id: string }>({
    url: "/manager/container/lxc_image_remove",
    method: "POST",
    data: { id },
  });
}

/** 创建前预检：参数、镜像、桥接口、资源与静态 IP 冲突 */
export function preflightLXCContainer(data: LXCCreateContainerOptions) {
  return request<LXCPreflightResult>({
    url: "/manager/container/lxc_container_preflight",
    method: "POST",
    data,
  });
}

/** 从缓存 / 本地镜像创建 LXC 容器 */
export function createLXCContainer(data: LXCCreateContainerOptions) {
  return request<LXCCreateTaskStart>({
    url: "/manager/container/lxc_container_create",
    method: "POST",
    data,
  });
}
