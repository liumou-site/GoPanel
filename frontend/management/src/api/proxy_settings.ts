/** 系统设置 — 代理地址 API（面板对外请求统一走代理，见 internal/pkg/httpx） */

import { request } from "@/api/client";
import type {
  SaveProxyParams,
  ProxyTestParams,
} from "@/types/manager/settings/request";
import type {
  ProxySettings,
  ProxyTestResponse,
} from "@/types/manager/settings/config_files";

/** 查询代理地址配置 */
export function getProxySettings() {
  return request<ProxySettings>({
    url: "/manager/settings/proxy",
    method: "GET",
  });
}

/** 保存代理地址（关闭时保留原地址，便于再次启用） */
export function saveProxySettings(data: SaveProxyParams) {
  return request<ProxySettings>({
    url: "/manager/settings/proxy",
    method: "POST",
    data,
  });
}

/** 代理连通性测试（经指定代理请求目标 URL，返回状态码与耗时） */
export function testProxySettings(data: ProxyTestParams) {
  return request<ProxyTestResponse>({
    url: "/manager/settings/proxy/test",
    method: "POST",
    data,
  });
}
