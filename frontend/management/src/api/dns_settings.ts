/** 系统设置 API（系统设置页 /manager/settings 使用） */

import { request } from "@/api/client";
import type {
  DnsSaveParams,
  DnsTestParams,
} from "@/types/manager/settings/request";
import type {
  DnsState,
  DnsTestResponse,
} from "@/types/manager/settings/config_files";

/** 查询自定义 DNS 配置与生效状态 */
export function getDnsSettings() {
  return request<DnsState>({
    url: "/manager/settings/dns",
    method: "GET",
  });
}

/** 保存并应用自定义 DNS（关闭时恢复系统默认） */
export function saveDnsSettings(data: DnsSaveParams) {
  return request<DnsState>({
    url: "/manager/settings/dns",
    method: "POST",
    data,
  });
}

/** 恢复系统默认 DNS */
export function revertDnsSettings() {
  return request<DnsState>({
    url: "/manager/settings/dns/revert",
    method: "POST",
  });
}

/** 连通性检测：对给定 IPv4 服务器执行真实 DNS 查询 */
export function testDnsSettings(data: DnsTestParams) {
  return request<DnsTestResponse>({
    url: "/manager/settings/dns/test",
    method: "POST",
    data,
  });
}
