/**
 * 宿主机 SSH 管理 API
 *
 * 对应后端 /ssh/* 路由（REST 风格，root-login / login-log 为连字符路径）：
 * - 概览/状态：GET /ssh/status、POST /ssh/restart
 * - 密钥：GET/POST /ssh/keys、POST /ssh/keys/generate、
 *   POST /ssh/keys/:id/toggle、DELETE /ssh/keys/:id
 * - 私钥：GET/POST /ssh/private-keys、GET/DELETE /ssh/private-keys/:name
 * - 守护：见 api/ssh_guardian.ts（GET /ssh/guardian、POST /ssh/guardian/*）
 * - 宿主机终端与安全码：见 api/ssh_terminal.ts
 * - root 登录：GET/POST /ssh/root-login（body {value}）
 * - 登录白名单：GET/POST /ssh/whitelist
 * - 登录日志：GET /ssh/login-log
 */

import { request } from "@/api/client";
import type {
  SSHCreatePrivateKeyParams,
  SSHImportPrivateKeyParams,
  SSHWhitelistEntry,
} from "@/types/ssh/request";
import type {
  SSHGeneratedKey,
  SSHKey,
  SSHKeyListResult,
  SSHLoginLogResult,
  SSHLoginMode,
  SSHLoginModeInfo,
  SSHLoginModeResult,
  SSHPrivateKeyCreateResult,
  SSHPrivateKeyDetailResult,
  SSHPrivateKeyListResult,
  SSHRootLogin,
  SSHStatusResult,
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

export function getSSHLoginMode() {
  return request<SSHLoginModeInfo>({
    url: "/ssh/login-mode",
    method: "GET",
  });
}

export function setSSHLoginMode(value: SSHLoginMode) {
  return request<SSHLoginModeResult>({
    url: "/ssh/login-mode",
    method: "POST",
    data: { value },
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
