/**
 * 宿主机 SSH 管理 API
 *
 * 对应后端 /ssh/* 路由（REST 风格，root-login / login-log 为连字符路径）：
 * - 概览/状态：GET /ssh/status、POST /ssh/restart
 * - 密钥：GET/POST /ssh/keys、POST /ssh/keys/generate、
 *   POST /ssh/keys/:id/toggle、DELETE /ssh/keys/:id
 * - 私钥：GET/POST /ssh/private-keys、GET/DELETE /ssh/private-keys/:name
 * - 守护：GET /ssh/guardian、POST /ssh/guardian/validate|enable|disable|restart、GET /ssh/guardian/logs
 * - root 登录：GET/POST /ssh/root-login（body {value}）
 * - 登录白名单：GET/POST /ssh/whitelist
 * - 登录日志：GET /ssh/login-log
 */

import { request } from "@/api/client";
import type {
  SSHCreatePrivateKeyParams,
  SSHGuardianParams,
  SSHImportPrivateKeyParams,
  SSHWhitelistEntry,
} from "@/types/ssh/request";
import type {
  SSHGeneratedKey,
  SSHGuardianStatus,
  SSHGuardianValidateResult,
  SSHKey,
  SSHKeyListResult,
  SSHLoginLogResult,
  SSHPrivateKeyCreateResult,
  SSHPrivateKeyDetailResult,
  SSHPrivateKeyListResult,
  SSHHostTerminalTicket,
  SSHRootLogin,
  SSHStatusResult,
  SSHTerminalAccess,
  SSHWhitelist,
  SSHWhitelistMode,
} from "@/types/ssh/response";

export function getSSHStatus() {
  return request<SSHStatusResult>({
    url: "/ssh/status",
    method: "GET",
  });
}

export function restartSSH(action: "reload" | "restart" = "reload") {
  return request<void>({
    url: "/ssh/restart",
    method: "POST",
    params: { action },
  });
}

export function getSSHKeys(user = "root") {
  return request<SSHKeyListResult>({
    url: "/ssh/keys",
    method: "GET",
    params: { user },
  });
}

export function addSSHKey(user: string, publicKey: string) {
  return request<{ key: SSHKey }>({
    url: "/ssh/keys",
    method: "POST",
    data: { user, public_key: publicKey },
  });
}

export function toggleSSHKey(
  user: string,
  id: string,
  disabled: boolean,
): Promise<void> {
  return request<void>({
    url: `/ssh/keys/${id}/toggle`,
    method: "POST",
    params: { user },
    data: { disabled },
  });
}

export function deleteSSHKey(user: string, id: string) {
  return request<void>({
    url: `/ssh/keys/${id}`,
    method: "DELETE",
    params: { user },
  });
}

export function generateSSHKey(data: {
  /** 上行参数：密钥类型（ssh-rsa / ecdsa 等） */
  type: string;
  /** 上行参数：密钥位数，可选 */
  bits?: number;
  /** 上行参数：备注，可选 */
  comment?: string;
}) {
  return request<{ key: SSHGeneratedKey }>({
    url: "/ssh/keys/generate",
    method: "POST",
    data,
  });
}

export function getSSHPrivateKeys(user = "root") {
  return request<SSHPrivateKeyListResult>({
    url: "/ssh/private-keys",
    method: "GET",
    params: { user },
  });
}

export function createSSHPrivateKey(data: SSHCreatePrivateKeyParams) {
  return request<SSHPrivateKeyCreateResult>({
    url: "/ssh/private-keys",
    method: "POST",
    data,
  });
}

/** 导入已有私钥（手动粘贴 / 文件上传共用；未加密私钥自动派生公钥与指纹） */
export function importSSHPrivateKey(data: SSHImportPrivateKeyParams) {
  return request<SSHPrivateKeyCreateResult>({
    url: "/ssh/private-keys/import",
    method: "POST",
    data,
  });
}

export function getSSHPrivateKey(name: string, user = "root") {
  return request<SSHPrivateKeyDetailResult>({
    url: `/ssh/private-keys/${encodeURIComponent(name)}`,
    method: "GET",
    params: { user },
  });
}

export function deleteSSHPrivateKey(name: string, user = "root") {
  return request<void>({
    url: `/ssh/private-keys/${encodeURIComponent(name)}`,
    method: "DELETE",
    params: { user },
  });
}

export function getSSHRootLogin() {
  return request<SSHRootLogin>({
    url: "/ssh/root-login",
    method: "GET",
  });
}

export function setSSHRootLogin(value: string) {
  return request<{ backup: string; value: string; label: string }>({
    url: "/ssh/root-login",
    method: "POST",
    data: { value },
  });
}

export function getSSHWhitelist() {
  return request<SSHWhitelist>({
    url: "/ssh/whitelist",
    method: "GET",
  });
}

export function setSSHWhitelist(
  mode: SSHWhitelistMode,
  entries: SSHWhitelistEntry[],
) {
  return request<{ backup: string; mode: string }>({
    url: "/ssh/whitelist",
    method: "POST",
    data: { mode, entries },
  });
}

export function getSSHLoginLogs(params: {
  /** 上行参数：用户/IP 关键字，可选 */
  keyword?: string;
  /** 上行参数：成功/失败筛选，可选 */
  success?: string;
  /** 上行参数：日志来源筛选，可选 */
  source?: string;
  /** 上行参数：最近天数，可选 */
  days?: number;
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
}) {
  return request<SSHLoginLogResult>({
    url: "/ssh/login-log",
    method: "GET",
    params,
  });
}

/** SSH 守护（ssh-guardian） */

export function getSSHGuardian() {
  return request<SSHGuardianStatus>({
    url: "/ssh/guardian",
    method: "GET",
  });
}

export function enableSSHGuardian(params?: SSHGuardianParams) {
  return request<SSHGuardianStatus>({
    url: "/ssh/guardian/enable",
    method: "POST",
    data: params ?? {},
  });
}

/** 校验自定义 SSH 服务名与配置源目录（不落盘、不改运行状态） */
export function validateSSHGuardian(params: SSHGuardianParams) {
  return request<SSHGuardianValidateResult>({
    url: "/ssh/guardian/validate",
    method: "POST",
    data: params,
  });
}

export function disableSSHGuardian() {
  return request<SSHGuardianStatus>({
    url: "/ssh/guardian/disable",
    method: "POST",
  });
}

export function restartSSHGuardian(params?: SSHGuardianParams) {
  return request<SSHGuardianStatus>({
    url: "/ssh/guardian/restart",
    method: "POST",
    data: params ?? {},
  });
}

export function getSSHGuardianLogs(lines = 100) {
  return request<{ logs: string }>({
    url: "/ssh/guardian/logs",
    method: "GET",
    params: { lines },
  });
}

/** 签发宿主机 Web 终端一次性票据（面板直接 fork PTY，不依赖 SSH 服务） */
export function createHostTerminalTicket() {
  return request<SSHHostTerminalTicket>({
    url: "/ssh/terminal_ticket",
    method: "POST",
  });
}

/** 查询宿主机终端访问管控信息（当前 IP 准入状态与 [terminal] allow_ips 生效名单） */
export function fetchTerminalAccess() {
  return request<SSHTerminalAccess>({
    url: "/ssh/terminal_access",
    method: "GET",
  });
}
