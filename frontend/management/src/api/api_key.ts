/** API Key 管理 API（系统设置 → API 密钥 使用） */

import { request } from "@/api/client";
import type { ApiKeySaveParams } from "@/types/manager/settings/request";
import type { ApiKeyState } from "@/types/manager/settings/apikey";

/** 查询 API Key 功能状态：总开关、Key 列表与当前客户端 IP */
export function getApiKeyState() {
  return request<ApiKeyState>({
    url: "/manager/apikey",
    method: "GET",
  });
}

/** 设置 API Key 功能总开关（关闭后全部 Key 立即失效） */
export function setApiKeyEnabled(enabled: boolean) {
  return request<{ enabled: boolean }>({
    url: "/manager/apikey/enabled",
    method: "POST",
    data: { enabled },
  });
}

/** 新建 API Key（白名单必填，不允许「任意地址」） */
export function createApiKey(data: ApiKeySaveParams) {
  return request<ApiKeyState["keys"][number]>({
    url: "/manager/apikey",
    method: "POST",
    data,
  });
}

/** 修改 API Key（密钥不变；whitelist 传 null 表示不修改） */
export function updateApiKey(id: string, data: ApiKeySaveParams) {
  return request<ApiKeyState["keys"][number]>({
    url: `/manager/apikey/${id}`,
    method: "PUT",
    data,
  });
}

/** 轮换 API Key（新密钥仅响应返回一次） */
export function rotateApiKey(id: string) {
  return request<ApiKeyState["keys"][number]>({
    url: `/manager/apikey/${id}/rotate`,
    method: "POST",
  });
}

/** 删除 API Key */
export function deleteApiKey(id: string) {
  return request<void>({
    url: `/manager/apikey/${id}`,
    method: "DELETE",
  });
}
