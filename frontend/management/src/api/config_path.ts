/** 服务路径配置 API（nginx / caddy 的配置目录与站点目录） */

import { request } from "@/api/client";
import type { ConfigPathSaveParams } from "@/types/manager/settings/request";
import type { ConfigPaths } from "@/types/manager/settings/response";

export function getConfigPaths() {
  return request<ConfigPaths>({ url: "/config-path", method: "GET" });
}

export function saveConfigPaths(data: ConfigPathSaveParams) {
  return request<ConfigPaths>({
    url: "/config-path",
    method: "POST",
    data,
  });
}

export function resetConfigPaths() {
  return request<ConfigPaths>({
    url: "/config-path/reset",
    method: "POST",
  });
}

export function detectConfigPaths() {
  return request<{
    detected: Record<string, string>;
    paths: ConfigPaths;
  }>({ url: "/config-path/detect", method: "GET" });
}
