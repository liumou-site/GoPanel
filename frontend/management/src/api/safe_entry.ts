/** 安全入口 API：随机登录路径的查看、启用与重置 */

import { request } from "@/api/client";
import type { SafeEntryInfo } from "@/types/manager/network/response";

export function getSafeEntry() {
  return request<SafeEntryInfo>({
    url: "/manager/safe_entry",
    method: "GET",
  });
}

export function toggleSafeEntry(enabled: boolean) {
  return request<SafeEntryInfo>({
    url: "/manager/safe_entry",
    method: "POST",
    data: { enabled },
  });
}

export function resetSafeEntry(path?: string) {
  return request<SafeEntryInfo>({
    url: "/manager/safe_entry/reset",
    method: "POST",
    data: { path: path || "" },
  });
}
