/** 容器管理 — LXC 专属镜像 API：镜像加速站、缓存/本地镜像、拉取、上传与从镜像创建容器。 */

import { request } from "@/api/client";
import type {
  LXCCreateContainerOptions,
  LXCCreateContainerResult,
  LXCMirrorCheckResult,
  LXCMirrorSettings,
  LXCImageEntry,
  LXCPullImageOptions,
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

/** 检测 LXC 镜像站（拉取 index-system 并统计镜像数量） */
export function checkLXCMirror(mirror: string) {
  return request<LXCMirrorCheckResult>({
    url: "/manager/container/lxc_mirror_check",
    method: "POST",
    data: { mirror },
  });
}

/** 列出 LXC 远程缓存镜像与本地导入镜像 */
export function getLXCImages() {
  return request<LXCImageEntry[]>({
    url: "/manager/container/lxc_images",
    method: "GET",
  });
}

/** 从镜像站拉取 LXC 镜像到本地缓存 */
export function pullLXCImage(data: LXCPullImageOptions) {
  return request<LXCImageEntry>({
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

/** 从缓存 / 本地镜像创建 LXC 容器 */
export function createLXCContainer(data: LXCCreateContainerOptions) {
  return request<LXCCreateContainerResult>({
    url: "/manager/container/lxc_container_create",
    method: "POST",
    data,
  });
}
