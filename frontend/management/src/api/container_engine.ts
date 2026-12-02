/** 容器管理 — 容器引擎 API：Docker / Kiri / Podman / nerdctl 端点切换与连通性探测 */

import { request } from "@/api/client";
import type {
  ContainerEngineOverview,
  ContainerEngineProbe,
  ContainerEngineSettings,
  DockerRuntimeState,
  SaveContainerEngineParams,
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

/** 测试指定端点连通性；留空表示测试当前生效端点 */
export function probeContainerEngine(data?: SaveContainerEngineParams) {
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
