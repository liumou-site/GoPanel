/**
 * 系统配置（面板设置）导入导出 API
 *
 * 三件事，对应「先看差异、再决定应用」的流程：
 * - 导出：下载可迁移的面板设置 JSON（访问地址 / DNS / 登录背景 / 时间同步 / 镜像站）
 * - 预览：上传配置包后逐项差异（只读，不写库、不改系统）
 * - 导入：应用选中项，未应用的项带回原因
 *
 * 不含业务数据与凭据类设置：业务数据用「软件升级 → 全量数据备份」，
 * config.toml 的白名单类配置只能由宿主机 shell 修改。
 */

import { request, requestBlob } from "@/api/client";
import type {
  TransferPlan,
  TransferResult,
} from "@/types/manager/settings/transfer";

/** 导出配置包（Blob，直接下载） */
export function exportSettingsBundle() {
  return requestBlob({
    url: "/manager/settings/transfer/export",
    method: "GET",
    params: { download: true },
  });
}

/** 预览配置包与本机的差异（上传 JSON，不落库） */
export function previewSettingsImport(file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<TransferPlan>({
    url: "/manager/settings/transfer/preview",
    method: "POST",
    data: form,
    timeout: 60000,
  });
}

/** 应用配置包中选中的配置项（keys 为空表示全部可应用项） */
export function importSettingsBundle(file: File, keys: string[]) {
  const form = new FormData();
  form.append("file", file);
  if (keys.length > 0) {
    form.append("keys", keys.join(","));
  }
  return request<TransferResult>({
    url: "/manager/settings/transfer/import",
    method: "POST",
    data: form,
    timeout: 60000,
  });
}
