/** SSL 证书托管与私有 CA API，对应后端 /certificate REST 路由 */

import { request, requestBlob } from "@/api/client";
import type {
  CertificateFormData,
  CertificateImportFormData,
} from "@/types/certificate/request";
import type {
  ACMECAItem,
  CertificateItem,
  CertificateListResult,
  CertificateStatusInfo,
  RenewSettingsInfo,
} from "@/types/certificate/response";

export function getCertificateList(params: {
  /** 上行参数：名称/域名关键字，可选 */
  keyword?: string;
  /** 上行参数：按来源筛选，可选 */
  source?: string;
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
}) {
  return request<CertificateListResult>({
    url: "/certificate",
    method: "GET",
    params,
  });
}

export function getCertificateStatus() {
  return request<CertificateStatusInfo>({
    url: "/certificate/status",
    method: "GET",
  });
}

export function getCertificateOptions() {
  return request<{ list: CertificateItem[]; total: number }>({
    url: "/certificate/options",
    method: "GET",
  });
}

export function getCertificateCAs() {
  return request<{ list: ACMECAItem[]; total: number }>({
    url: "/certificate/cas",
    method: "GET",
  });
}

/** 云平台签发：创建后台任务，返回任务 ID（前端轮询任务详情看步骤与进度） */
export function issueACMECertificate(data: CertificateFormData) {
  return request<{ task_id: string }>({
    url: "/certificate/acme",
    method: "POST",
    data,
  });
}

/** 云平台续期：创建后台任务，返回任务 ID（同一证书已有运行中任务时后端返回 400） */
export function renewACMECertificate(id: number, domains?: string[]) {
  return request<{ task_id: string }>({
    url: `/certificate/${id}/renew-acme`,
    method: "POST",
    data: { domains: domains?.join(",") },
  });
}

export function getRenewSettings() {
  return request<RenewSettingsInfo>({
    url: "/certificate/renew-settings",
    method: "GET",
  });
}

export function saveRenewSettings(data: {
  /** 上行参数：是否启用自动续期，可选 */
  enabled?: boolean;
  /** 上行参数：提前多少天续期 */
  before_days: number;
  /** 上行参数：失败后是否重试，可选 */
  retry_enabled?: boolean;
  /** 上行参数：重试间隔（分钟），可选 */
  interval_minutes?: number;
}) {
  return request<RenewSettingsInfo>({
    url: "/certificate/renew-settings",
    method: "POST",
    data,
  });
}

export function checkCertificateRenew() {
  return request<{ renewed: number; label: string }>({
    url: "/certificate/renew-check",
    method: "POST",
  });
}

export function issueCertificate(data: CertificateFormData) {
  return request<CertificateItem>({
    url: "/certificate",
    method: "POST",
    data,
  });
}

export function editCertificate(id: number, data: CertificateFormData) {
  return request<CertificateItem>({
    url: `/certificate/${id}`,
    method: "PUT",
    data,
  });
}

export function renewCertificate(id: number, domains?: string[]) {
  return request<CertificateItem>({
    url: `/certificate/${id}/renew`,
    method: "POST",
    data: { domains: domains?.join(",") },
  });
}

export function deleteCertificate(id: number) {
  return request<void>({
    url: `/certificate/${id}`,
    method: "DELETE",
  });
}

export function downloadCACert() {
  return requestBlob({
    url: "/certificate/ca",
    method: "GET",
    responseType: "blob",
  });
}

export function downloadCert(id: number) {
  return requestBlob({
    url: `/certificate/${id}/download`,
    method: "GET",
    responseType: "blob",
  });
}

/** 导入第三方/商业证书（粘贴证书与私钥 PEM，后端校验匹配） */
export function importCertificate(data: CertificateImportFormData) {
  return request<CertificateItem>({
    url: "/certificate/import",
    method: "POST",
    data,
  });
}

/** 证书导出格式：pem=证书链+私钥合并 / zip=分离文件压缩包 / pfx=PKCS#12 */
export type CertificateExportFormat = "pem" | "zip" | "pfx";

/** 导出证书（format 缺省为 pem 合并 PEM；pfx 需提供打开密码） */
export function exportCertificate(
  id: number,
  format: CertificateExportFormat = "pem",
  password?: string,
) {
  return requestBlob({
    url: `/certificate/${id}/export`,
    method: "GET",
    responseType: "blob",
    params: { format, password: password || undefined },
  });
}
