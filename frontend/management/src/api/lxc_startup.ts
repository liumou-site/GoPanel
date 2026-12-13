/** LXC 容器开机自启与启动顺序接口。 */
import { request } from "@/api/client";
import type {
  LXCStartupInfo,
  LXCStartupUpdate,
} from "@/types/container/lxc_startup";

/** 查询 LXC 容器启动策略 */
export function getLXCStartup(name: string) {
  return request<LXCStartupInfo>({
    url: "/manager/container/lxc_container_startup",
    method: "GET",
    params: { name },
  });
}

/** 调整 LXC 容器启动策略（只写配置，不启停容器） */
export function updateLXCStartup(data: LXCStartupUpdate) {
  return request<LXCStartupInfo>({
    url: "/manager/container/lxc_container_startup_update",
    method: "POST",
    data,
  });
}
