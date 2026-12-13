/** LXC 容器模板、克隆与镜像导出 API。 */
import { request, requestBlob } from "@/api/client";
import type { LXCImageEntry } from "@/types/container/lxc_image";

export interface LXCTemplateResult {
  image: LXCImageEntry;
  restarted: boolean;
}

export interface LXCCloneResult {
  name: string;
  new_name: string;
  container_id: number;
  rootfs_type: string;
  started: boolean;
  start_error?: string;
  warnings?: string[];
}

export function createLXCTemplate(data: {
  name: string;
  template_name: string;
}) {
  return request<LXCTemplateResult>({
    url: "/manager/container/lxc_container_template",
    method: "POST",
    data,
    timeout: 0,
  });
}

export function cloneLXCContainer(data: {
  name: string;
  new_name: string;
  start?: boolean;
}) {
  return request<LXCCloneResult>({
    url: "/manager/container/lxc_container_clone",
    method: "POST",
    data,
    timeout: 0,
  });
}

/** 导出 rootfs tar.gz：请求可能持续几分钟，关闭 30s 默认超时。 */
export function exportLXCContainer(name: string) {
  return requestBlob({
    url: "/manager/container/lxc_container_export",
    method: "POST",
    data: { name },
    timeout: 0,
  });
}
