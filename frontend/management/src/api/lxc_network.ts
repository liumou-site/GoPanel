/** 容器管理 — LXC 专属网络 API：宿主机桥接口列表（只读）。 */

import { request } from "@/api/client";
import type { LXCBridgeItem } from "@/types/container/lxc_network";

/** 读取宿主机桥接口（LXC 引擎下的网络视图） */
export function getLXCBridges() {
  return request<LXCBridgeItem[]>({
    url: "/manager/container/lxc_bridges",
    method: "GET",
  });
}
