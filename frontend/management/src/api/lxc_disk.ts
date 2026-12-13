/** 容器管理 — LXC 容器磁盘容量与扩容 API。 */

import { request } from "@/api/client";
import type {
  LXCDiskInfo,
  LXCDiskResizeResult,
} from "@/types/container/lxc_disk";

/** 查询 LXC 容器磁盘容量 */
export function getLXCDisk(name: string) {
  return request<LXCDiskInfo>({
    url: "/manager/container/lxc_container_disk",
    method: "GET",
    params: { name },
  });
}

/** 扩容 LXC 容器磁盘（目录型 rootfs 会复制为独立 loop 镜像） */
export function resizeLXCDisk(data: { name: string; target_bytes: number }) {
  return request<LXCDiskResizeResult>({
    url: "/manager/container/lxc_container_disk_resize",
    method: "POST",
    data,
    timeout: 600000,
  });
}
