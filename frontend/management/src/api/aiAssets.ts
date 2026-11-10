/** AI 平台资产接口层：平台、账户、状态余额与运维助手绑定 */

import { request } from "@/api/client";
import type {
  AiAccountQuery,
  AiAccountSave,
  AiModelProbeInput,
  AiPlatformSave,
  AiRefreshInput,
  AiRefreshKind,
} from "@/types/aiAsset";
import type {
  AiAccount,
  AiAccountStatus,
  AiBindingView,
  AiPlatform,
  AiRefreshSummary,
} from "@/types/aiAsset";

const BASE = "/aiasset";

export function getAiPlatforms() {
  return request<AiPlatform[]>({ url: `${BASE}/platforms`, method: "GET" });
}

export function saveAiPlatform(data: AiPlatformSave) {
  return request<AiPlatform>({
    url: `${BASE}/platforms`,
    method: "POST",
    data,
  });
}

export function deleteAiPlatform(uuid: string) {
  return request<null>({ url: `${BASE}/platforms/${uuid}`, method: "DELETE" });
}

/** 实时拉取平台官方模型清单（不落库）：账户表单取候选模型用 */
export function probeAiPlatformModels(uuid: string, data: AiModelProbeInput) {
  return request<string[]>({
    url: `${BASE}/platforms/${uuid}/models`,
    method: "POST",
    data,
  });
}

export function syncAiPlatformModels(uuid: string, accountUuid: string) {
  return request<string[]>({
    url: `${BASE}/platforms/${uuid}/sync-models`,
    method: "POST",
    data: { account_uuid: accountUuid },
  });
}

export function getAiAccounts(query: AiAccountQuery = {}) {
  const params = new URLSearchParams();
  if (query.keyword) params.set("keyword", query.keyword);
  if (query.platform_uuid) params.set("platform_uuid", query.platform_uuid);
  if (query.verified_only) params.set("verified_only", "true");
  const qs = params.toString();
  return request<AiAccount[]>({
    url: `${BASE}/accounts${qs ? `?${qs}` : ""}`,
    method: "GET",
  });
}

export function saveAiAccount(data: AiAccountSave) {
  return request<AiAccount>({ url: `${BASE}/accounts`, method: "POST", data });
}

export function deleteAiAccount(uuid: string) {
  return request<null>({ url: `${BASE}/accounts/${uuid}`, method: "DELETE" });
}

export function verifyAiAccount(uuid: string) {
  return request<AiAccountStatus>({
    url: `${BASE}/accounts/${uuid}/verify`,
    method: "POST",
  });
}

export function refreshAiAccountStatus(data: AiRefreshInput) {
  return request<AiAccountStatus>({
    url: `${BASE}/status/refresh`,
    method: "POST",
    data,
  });
}

export function refreshAllAiAccountStatus(kind: AiRefreshKind = "all") {
  return request<AiRefreshSummary>({
    url: `${BASE}/status/refresh-all`,
    method: "POST",
    data: { kind },
  });
}

export function getAiBinding() {
  return request<AiBindingView>({ url: "/ai/binding", method: "GET" });
}

export function setAiBinding(accountUuid: string) {
  return request<AiBindingView>({
    url: "/ai/binding",
    method: "PUT",
    data: { account_uuid: accountUuid },
  });
}
