/** LXC 容器模板、克隆与镜像导出 API。 */
import { request, requestBlob } from "@/api/client";

export interface LXCTemplateTaskResult {
  task_id: string;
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

/** 创建模板制作后台任务，返回 task_id；制作过程在任务中心继续执行。 */
export function createLXCTemplate(data: {
  name: string;
  template_name: string;
}) {
  return request<LXCTemplateTaskResult>({
    url: "/manager/container/lxc_container_template",
    method: "POST",
    data,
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
