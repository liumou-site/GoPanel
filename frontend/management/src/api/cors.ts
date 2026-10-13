/** 跨域(CORS)设置 API */

import { request } from "@/api/client";
import type { CorsSaveParams } from "@/types/manager/settings/request";
import type { CorsResult } from "@/types/manager/settings/config_files";

export function getCorsConfig() {
  return request<CorsResult>({
    url: "/cors",
    method: "GET",
  });
}

export function saveCorsConfig(data: CorsSaveParams) {
  return request<CorsResult>({
    url: "/cors",
    method: "POST",
    data,
  });
}

export function resetCorsConfig() {
  return request<CorsResult>({
    url: "/cors/reset",
    method: "POST",
  });
}
