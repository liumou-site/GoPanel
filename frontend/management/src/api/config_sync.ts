/** 配置同步 API（本地配置文件 ↔ 数据库） */

import { request } from "@/api/client";
import type {
  ConfigFileContent,
  ConfigFileListResult,
  ConfigFileSaveResult,
  ConfigSyncResult,
  ConfigSyncScanResult,
  SyncKind,
} from "@/types/manager/settings/config_files";

export function scanConfigSync(kind: SyncKind = "") {
  return request<ConfigSyncScanResult>({
    url: "/config-sync/scan",
    method: "GET",
    params: kind ? { kind } : undefined,
  });
}

export function importLocalConfigSync(kind: SyncKind = "") {
  return request<ConfigSyncResult>({
    url: "/config-sync/import_local",
    method: "POST",
    params: kind ? { kind } : undefined,
  });
}

export function exportLocalConfigSync() {
  return request<ConfigSyncResult>({
    url: "/config-sync/export_local",
    method: "POST",
  });
}

/** 配置文件在线编辑：列出 / 读取 / 保存 / 重载 */

export function listConfigSyncFiles(kind: SyncKind) {
  return request<ConfigFileListResult>({
    url: "/config-sync/files",
    method: "GET",
    params: { kind },
  });
}

export function readConfigSyncFile(kind: SyncKind, path: string, target = "") {
  return request<ConfigFileContent>({
    url: "/config-sync/file",
    method: "GET",
    params: { kind, path, target: target || undefined },
  });
}

export function saveConfigSyncFile(data: {
  kind: SyncKind;
  path: string;
  content: string;
  force?: boolean;
  /** 落盘目标键（聚合视图的文件按其目标校验目录白名单） */
  target?: string;
}) {
  return request<ConfigFileSaveResult>({
    url: "/config-sync/file",
    method: "POST",
    data,
  });
}

export function reloadConfigSyncService(kind: Exclude<SyncKind, "">) {
  return request<void>({
    url: "/config-sync/reload",
    method: "POST",
    data: { kind },
  });
}
