/** 容器管理 — 容器引擎 API：Docker / Kiri / Podman / nerdctl 端点切换与连通性探测 */

import { request } from "@/api/client";
import type {
  ContainerEngineKind,
  ContainerEngineOverview,
  ContainerEngineProbe,
  ContainerEngineSettings,
  DockerRuntimeState,
  RemoteEngineEntry,
  RemoteEngineTLS,
  SaveContainerEngineParams,
  UserEngineEntry,
} from "@/types/manager/settings/container_engine";

/** 读取当前容器引擎设置与本机引擎候选 */
export function getContainerEngine() {
  return request<ContainerEngineOverview>({
    url: "/manager/settings/container_engine",
    method: "GET",
  });
}

/** 保存容器引擎设置（保存前服务端会做一次连通性探测） */
export function saveContainerEngine(data: SaveContainerEngineParams) {
  return request<ContainerEngineSettings>({
    url: "/manager/settings/container_engine",
    method: "POST",
    data,
  });
}

/** 测试指定端点连通性；留空表示测试当前生效端点。tls 用于尚未保存的远程引擎 */
export function probeContainerEngine(
  data?: SaveContainerEngineParams & { tls?: RemoteEngineTLS },
) {
  return request<ContainerEngineProbe>({
    url: "/manager/settings/container_engine/probe",
    method: "POST",
    data: data ?? {},
  });
}

/** 查询 Docker 页当前运行时状态（显式调用，不随每个列表请求探测） */
export function getDockerRuntime() {
  return request<DockerRuntimeState>({
    url: "/manager/container/runtime",
    method: "GET",
  });
}

/** 可选系统用户列表（已有用户；面板不创建用户） */
export function listContainerEngineUsers(): Promise<string[]> {
  return request<string[]>({
    url: "/manager/settings/container_engine/users",
    method: "GET",
  });
}

/** 添加用户级（非 root）Kiri / Podman 引擎；端点未运行时会以该用户自动初始化 */
export function addUserContainerEngine(input: {
  kind: ContainerEngineKind;
  username: string;
}): Promise<UserEngineEntry & { initialized?: boolean }> {
  return request<UserEngineEntry & { initialized?: boolean }>({
    url: "/manager/settings/container_engine/user_engines",
    method: "POST",
    data: input,
  });
}

/** 移除用户级引擎纳管（仅解除绑定，不停止引擎） */
export function removeUserContainerEngine(endpoint: string) {
  return request<void>({
    url: "/manager/settings/container_engine/user_engines",
    method: "DELETE",
    data: { endpoint },
  });
}

/** 添加远程（tcp）容器引擎；添加前服务端会探测连通性 */
export function addRemoteContainerEngine(input: {
  label: string;
  kind: ContainerEngineKind;
  endpoint: string;
  tls?: RemoteEngineTLS;
}): Promise<RemoteEngineEntry> {
  return request<RemoteEngineEntry>({
    url: "/manager/settings/container_engine/remote_engines",
    method: "POST",
    data: input,
  });
}

/** 移除远程引擎纳管（仅解除绑定，不影响远端服务） */
export function removeRemoteContainerEngine(endpoint: string) {
  return request<void>({
    url: "/manager/settings/container_engine/remote_engines",
    method: "DELETE",
    data: { endpoint },
  });
}
