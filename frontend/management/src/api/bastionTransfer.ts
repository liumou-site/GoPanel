/**
 * 堡垒机主机清单导入 / 导出 API
 *
 * 导入：上传 ~/.ssh/config 或自建清单（txt/csv），服务端解析后逐台落库；
 * 导出：按列表筛选条件生成清单文本，勾选凭据明文时需通过安全码校验。
 */

import { request } from "@/api/client";
import type {
  BastionExportOptions,
  BastionImportOptions,
} from "@/types/bastion/request";
import type {
  BastionExportResult,
  BastionImportResult,
} from "@/types/bastion/response";

export function importBastionHosts(
  file: File,
  options: BastionImportOptions = {},
) {
  const formData = new FormData();
  formData.append("file", file);
  if (options.format) {
    formData.append("format", options.format);
  }
  if (options.group_mode) {
    formData.append("group_mode", options.group_mode);
  }
  if (options.group_uuid) {
    formData.append("group_uuid", options.group_uuid);
  }
  if (options.username) {
    formData.append("username", options.username);
  }
  if (options.auth_type) {
    formData.append("auth_type", options.auth_type);
  }
  if (options.password) {
    formData.append("password", options.password);
  }
  if (options.private_key) {
    formData.append("private_key", options.private_key);
  }
  if (options.passphrase) {
    formData.append("passphrase", options.passphrase);
  }
  if (options.remark) {
    formData.append("remark", options.remark);
  }
  formData.append("overwrite", options.overwrite ? "Y" : "N");
  return request<BastionImportResult>({
    url: "/bastion/import",
    method: "POST",
    data: formData,
    timeout: 120000,
    requestOptions: { joinTime: false },
  });
}

function bastionExportParams(options: BastionExportOptions) {
  return {
    format: options.format || "ssh_config",
    keyword: options.keyword || "",
    group_uuid: options.group_uuid || "",
    status: options.status || "",
    include_password: options.include_password ? "Y" : "N",
    include_private_key: options.include_private_key ? "Y" : "N",
    include_passphrase: options.include_passphrase ? "Y" : "N",
    security_code: options.security_code || "",
  };
}

export function exportBastionHosts(options: BastionExportOptions = {}) {
  return request<BastionExportResult>({
    url: "/bastion/export",
    method: "GET",
    params: bastionExportParams(options),
  });
}
