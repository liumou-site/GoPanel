/** 容器引擎能力矩阵 API */
import { request } from "@/api/client";
import type { ContainerEngineCapabilities } from "@/types/container/capabilities";

export function getContainerEngineCapabilities(params?: {
  engine?: string;
  endpoint?: string;
}) {
  return request<ContainerEngineCapabilities>({
    url: "/manager/container/engine_capabilities",
    method: "GET",
    params,
  });
}
