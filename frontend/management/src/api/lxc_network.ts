/** 容器管理 — LXC 专属网络 API：宿主机桥接口与网络创建 / 修复。 */

import { request } from "@/api/client";
import type {
  LXCBridgeItem,
  LXCHostInterfaceItem,
  LXCNetworkOptions,
  LXCNetworkStatus,
} from "@/types/container/lxc_network";

/** 读取创建容器可用的宿主网卡（Linux 桥 + 物理网卡） */
export function getLXCNetworkInterfaces() {
  return request<LXCHostInterfaceItem[]>({
    url: "/manager/container/lxc_network_interfaces",
    method: "GET",
  });
}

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
