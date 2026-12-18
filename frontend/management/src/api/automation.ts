/** 自动化部署 API：runner-go 接入与接收镜像更新任务、应用自动更新 */
import { request } from "@/api/client";
import type { ListResult } from "@/types/common";
import type {
  RunnerLinkData,
  SaveRunnerLinkPayload,
  StoreAutoUpdateData,
  StoreAutoUpdateSettings,
  StoreUpdateRecord,
  StoreUpdateRecordQuery,
} from "@/types/automation";

export function getRunnerLink() {
  return request<RunnerLinkData>({
    url: "/manager/settings/runner-link",
    method: "GET",
  });
}

export function saveRunnerLink(data: SaveRunnerLinkPayload) {
  return request<RunnerLinkData>({
    url: "/manager/settings/runner-link",
    method: "POST",
    data,
  });
}

export function resetRunnerLink() {
  return request<RunnerLinkData>({
    url: "/manager/settings/runner-link/reset",
    method: "POST",
  });
}

export function getStoreAutoUpdate() {
  return request<StoreAutoUpdateData>({
    url: "/manager/settings/store-auto-update",
    method: "GET",
  });
}

export function saveStoreAutoUpdate(data: {
  enabled: boolean;
  interval_minutes: number;
}) {
  return request<StoreAutoUpdateSettings>({
    url: "/manager/settings/store-auto-update",
    method: "POST",
    data,
  });
}

export function runStoreAutoUpdate() {
  return request<{ task_id: string }>({
    url: "/manager/settings/store-auto-update/run",
    method: "POST",
  });
}

export function getStoreUpdateRecords(params: StoreUpdateRecordQuery) {
  return request<ListResult<StoreUpdateRecord>>({
    url: "/store/updates",
    method: "GET",
    params,
  });
}
