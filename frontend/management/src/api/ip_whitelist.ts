/** IP 白名单 API */

import { request } from "@/api/client";
import type { IpWhitelistListResult } from "@/types/manager/network/response";

export function getIpWhitelist() {
  return request<IpWhitelistListResult>({
    url: "/ip-whitelist",
    method: "GET",
  });
}

export function addIpWhitelist(data: {
  /** 上行参数：IP 地址 */
  ip: string;
  /** 上行参数：备注，可选 */
  remark?: string;
}) {
  return request<void>({
    url: "/ip-whitelist",
    method: "POST",
    data,
  });
}

/** 删除白名单条目：后端按 IP 删除（DELETE /ip-whitelist，body {ip}） */
export function deleteIpWhitelist(ip: string) {
  return request<void>({
    url: "/ip-whitelist",
    method: "DELETE",
    data: { ip },
  });
}

export function getCurrentIp() {
  return request<{ ip: string }>({
    url: "/ip-whitelist/current_ip",
    method: "GET",
  });
}
