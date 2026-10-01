/** IP 黑名单（登录失败锁定）API：仅存内存，重启失效 */

import { request } from "@/api/client";
import type { IpBlacklistResult } from "@/types/manager/network/response";

export function getIpBlacklist() {
  return request<IpBlacklistResult>({
    url: "/login-lock",
    method: "GET",
  });
}

export function unlockIpBlacklist(ip?: string) {
  return request<{ unlocked: string[] }>({
    url: "/login-lock/unlock",
    method: "POST",
    data: { ip: ip || "all" },
  });
}
