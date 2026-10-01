/**
 * 系统服务管理 API
 *
 * 对应后端 /manager/services 路由（internal/handler/services）：
 * - 总览：GET /manager/services（环境信息 + 全部服务状态）
 * - 配置：GET /manager/services/:name/config?path=（按需读取配置文件）
 * - 操作：POST /manager/services/:name/:action（start/stop/restart/reload/enable/disable）
 */

import { request } from "@/api/client";
import type {
  ServiceAction,
  ServiceActionResult,
  ServiceFileContent,
  ServiceSnapshot,
  ServiceStatus,
} from "@/types/services/response";

/** 服务管理总览：环境信息 + 清单内全部服务状态 */
export function getServices() {
  return request<ServiceSnapshot>({
    url: "/manager/services",
    method: "GET",
  });
}

/** 单服务状态查询（多实例时按 container 指定目标容器，缺省走默认选择） */
export function getService(name: string, container?: string) {
  return request<ServiceStatus>({
    url: `/manager/services/${name}`,
    method: "GET",
    params: container ? { container } : undefined,
  });
}

/** 按需读取配置文件内容（容器服务自动经挂载映射或 Docker API 读取） */
export function getServiceConfig(
  name: string,
  path: string,
  container?: string,
) {
  return request<ServiceFileContent>({
    url: `/manager/services/${name}/config`,
    method: "GET",
    params: container ? { path, container } : { path },
  });
}

/** 对指定服务执行 systemd 生命周期操作 */
export function serviceAction(name: string, action: ServiceAction) {
  return request<ServiceActionResult>({
    url: `/manager/services/${name}/${action}`,
    method: "POST",
  });
}
