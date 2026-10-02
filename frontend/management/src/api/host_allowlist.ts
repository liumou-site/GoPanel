/** 访问 URL 白名单 API */

import { request } from "@/api/client";
import type { HostAllowlistConfig } from "@/types/manager/network/response";

/** 获取当前访问白名单配置 */
export function getHostAllowlist() {
  return request<HostAllowlistConfig>({
    url: "/manager/host-allowlist",
    method: "GET",
  });
}

/** 保存访问白名单配置（开关 + 主机列表一次性提交） */
export function saveHostAllowlist(data: {
  /** 上行参数：是否启用 */
  enabled: boolean;
  /** 上行参数：白名单主机（域名 / IP，支持 *. 前缀通配） */
  hosts: string[];
}) {
  return request<HostAllowlistConfig>({
    url: "/manager/host-allowlist",
    method: "POST",
    data,
  });
}
