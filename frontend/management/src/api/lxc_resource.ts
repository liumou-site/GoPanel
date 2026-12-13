/** 容器管理 — LXC 容器 CPU / 内存规格查询与调整 API。 */

import { request } from "@/api/client";
import type {
  LXCResourceInfo,
  LXCResourceUpdate,
} from "@/types/container/lxc_resource";

/** 查询 LXC 容器 CPU / 内存规格及当前使用率 */
export function getLXCResource(name: string) {
  return request<LXCResourceInfo>({
    url: "/manager/container/lxc_container_resource",
    method: "GET",
    params: { name },
  });
}

/** 调整 LXC 容器 CPU / 内存规格；运行中的容器会热更新 cgroup */
export function updateLXCResource(data: LXCResourceUpdate) {
  return request<LXCResourceInfo>({
    url: "/manager/container/lxc_container_resource_update",
    method: "POST",
    data,
    timeout: 120000,
  });
}
