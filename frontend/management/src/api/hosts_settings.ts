/** 系统设置 API — 主机 hosts（/etc/hosts）管理 */

import { request } from "@/api/client";
import type {
  HostsSaveParams,
  HostsView,
} from "@/types/manager/settings/hosts";

/** 查询 /etc/hosts 全部行（解析记录 + 原样保留行）与写权限探测 */
export function getHostsSettings() {
  return request<HostsView>({
    url: "/manager/settings/hosts",
    method: "GET",
  });
}

/** 保存 /etc/hosts（后端先备份到 /etc/hosts.gopanel.bak 再原子写回） */
export function saveHostsSettings(data: HostsSaveParams) {
  return request<HostsView>({
    url: "/manager/settings/hosts",
    method: "POST",
    data,
  });
}
