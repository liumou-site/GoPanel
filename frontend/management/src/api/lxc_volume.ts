/** 容器管理 — LXC 附加磁盘 API。 */

import { request } from "@/api/client";
import type {
  LXCAttachedDisk,
  LXCDiskActionResult,
} from "@/types/container/lxc_volume";

/** 列出 LXC 容器附加磁盘 */
export function listLXCDisks(name: string) {
  return request<LXCAttachedDisk[]>({
    url: "/manager/container/lxc_disks",
    method: "GET",
    params: { name },
  });
}

/** 创建 LXC 附加磁盘；target 非空时立即挂载 */
export function createLXCDisk(data: {
  name: string;
  disk_name: string;
  target?: string;
}) {
  return request<LXCDiskActionResult>({
    url: "/manager/container/lxc_disk_create",
    method: "POST",
    data,
    timeout: 180000,
  });
}

/** 挂载 LXC 附加磁盘 */
export function attachLXCDisk(data: {
  name: string;
  disk_name: string;
  target: string;
}) {
  return request<LXCDiskActionResult>({
    url: "/manager/container/lxc_disk_attach",
    method: "POST",
    data,
    timeout: 180000,
  });
}

/** 卸载 LXC 附加磁盘 */
export function detachLXCDisk(data: { name: string; disk_name: string }) {
  return request<LXCDiskActionResult>({
    url: "/manager/container/lxc_disk_detach",
    method: "POST",
    data,
    timeout: 180000,
  });
}

/** 删除 LXC 附加磁盘（需先卸载） */
export function removeLXCDisk(data: { name: string; disk_name: string }) {
  return request<LXCDiskActionResult>({
    url: "/manager/container/lxc_disk_remove",
    method: "POST",
    data,
    timeout: 60000,
  });
}
