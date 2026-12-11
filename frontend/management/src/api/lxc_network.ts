/** 容器管理 — LXC 专属网络 API：宿主机桥接口与网络创建 / 修复。 */

import { request } from "@/api/client";
import type {
  LXCBridgeItem,
  LXCNetworkOptions,
  LXCNetworkStatus,
} from "@/types/container/lxc_network";

/** 读取宿主机桥接口（LXC 引擎下的网络视图） */
export function getLXCBridges() {
  return request<LXCBridgeItem[]>({
    url: "/manager/container/lxc_bridges",
    method: "GET",
  });
}

/** 检查桥、地址、DHCP、转发与 NAT 是否齐备 */
export function getLXCNetworkStatus(bridge?: string) {
  return request<LXCNetworkStatus>({
    url: "/manager/container/lxc_network",
    method: "GET",
    params: bridge ? { bridge } : undefined,
  });
}

/** 创建或修复 LXC 网络（幂等） */
export function ensureLXCNetwork(options: LXCNetworkOptions = {}) {
  return request<LXCNetworkStatus>({
    url: "/manager/container/lxc_network",
    method: "POST",
    data: options,
  });
}
