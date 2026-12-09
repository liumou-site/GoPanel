/** Docker 网络管理 API：创建 / 更新 / 删除 / 连接容器 / 断开容器（ISSUE #93） */

import { request } from "@/api/client";
import type {
  DockerNetworkConnectInput,
  DockerNetworkCreateInput,
  DockerNetworkCreateResult,
  DockerNetworkUpdateInput,
  DockerNetworkUpdateResult,
} from "@/types/container/network";

/** 创建网络（支持 IPv4 / IPv6 双栈） */
export function createDockerNetwork(input: DockerNetworkCreateInput) {
  return request<DockerNetworkCreateResult>({
    url: "/manager/container/network_create",
    method: "POST",
    data: input,
  });
}

/** 删除网络（被容器占用时由引擎拒绝） */
export function removeDockerNetwork(id: string, endpoint?: string) {
  return request<void>({
    url: "/manager/container/network_remove",
    method: "POST",
    params: { id, endpoint },
  });
}

/** 连接容器到指定网络 */
export function connectDockerNetwork(
  id: string,
  input: DockerNetworkConnectInput,
  endpoint?: string,
) {
  return request<void>({
    url: "/manager/container/network_connect",
    method: "POST",
    params: { id, endpoint },
    data: input,
  });
}

/** 断开容器与网络（force=true 时强制断开运行中容器） */
export function disconnectDockerNetwork(
  id: string,
  container: string,
  force = false,
  endpoint?: string,
) {
  return request<void>({
    url: "/manager/container/network_disconnect",
    method: "POST",
    params: { id, container, force, endpoint },
  });
}

/** 更新网络配置（Docker 语义为重建网络，需先断开网络内所有容器） */
export function updateDockerNetwork(
  id: string,
  input: DockerNetworkUpdateInput,
  endpoint?: string,
) {
  return request<DockerNetworkUpdateResult>({
    url: "/manager/container/network_update",
    method: "POST",
    params: { id, endpoint },
    data: input,
  });
}
