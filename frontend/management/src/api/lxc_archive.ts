/** LXC 容器模板、克隆与镜像导出 API（均为后台任务，返回 task_id）。 */
import { request } from "@/api/client";

/** 创建模板制作后台任务，返回 task_id；制作过程在任务中心继续执行。 */
export function createLXCTemplate(data: {
  name: string;
  template_name: string;
}) {
  return request<{ task_id: string }>({
    url: "/manager/container/lxc_container_template",
    method: "POST",
    data,
  });
}

/** 克隆容器后台任务：复制 rootfs 与面板附加磁盘，分配新数字 ID */
export function cloneLXCContainer(data: {
  name: string;
  new_name: string;
  start?: boolean;
}) {
  return request<{ task_id: string }>({
    url: "/manager/container/lxc_container_clone",
    method: "POST",
    data,
  });
}

/** 导出容器 rootfs 后台任务：打包为 tar.gz 落任务产物，任务中心下载 */
export function exportLXCContainer(name: string) {
  return request<{ task_id: string }>({
    url: "/manager/container/lxc_container_export",
    method: "POST",
    data: { name },
  });
}
