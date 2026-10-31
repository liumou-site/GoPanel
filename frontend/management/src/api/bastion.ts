/**
 * 堡垒机 SSH 主机管理 API
 *
 * 对应后端 /bastion/* 路由（REST 风格）：
 * - 概览：GET /bastion/status
 * - 主机：GET/POST /bastion/hosts，PUT/DELETE /bastion/hosts/:uuid，POST /bastion/hosts/:uuid/check
 * - 分组：GET /bastion/groups
 * - 安全码：GET /bastion/security，POST /bastion/security/{verify,set,toggle}
 *
 * 凭据（密码/私钥）仅在提交时上行，服务端加密存储，接口不回传明文，
 * 因此列表仅以 has_password / has_key 描述凭据是否已配置。
 */

import { request } from "@/api/client";
import type {
  BastionConnectPayload,
  BastionHostFormData,
  BastionHostFormCheckPayload,
} from "@/types/bastion/request";
import type {
  BastionCheckResult,
  BastionConnectTicket,
  BastionGroup,
  BastionHost,
  BastionHostListResult,
  BastionLocalKeyList,
  BastionSecurityState,
  BastionStatus,
} from "@/types/bastion/response";

export function getBastionStatus() {
  return request<BastionStatus>({
    url: "/bastion/status",
    method: "GET",
  });
}

export function getBastionList(params: {
  /** 上行参数：名称/地址/用户关键字，可选 */
  keyword?: string;
  /** 上行参数：按分组 UUID 筛选，可选 */
  group_uuid?: string;
  /** 上行参数：按状态筛选，可选 */
  status?: string;
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
}) {
  return request<BastionHostListResult>({
    url: "/bastion/hosts",
    method: "GET",
    params,
  });
}

export function addBastion(data: BastionHostFormData) {
  return request<BastionHost>({
    url: "/bastion/hosts",
    method: "POST",
    data,
  });
}

export function editBastion(uuid: string, data: BastionHostFormData) {
  return request<BastionHost>({
    url: `/bastion/hosts/${uuid}`,
    method: "PUT",
    data,
  });
}

export function deleteBastion(uuid: string) {
  return request<void>({
    url: `/bastion/hosts/${uuid}`,
    method: "DELETE",
  });
}

export function checkBastionHost(uuid: string) {
  return request<BastionCheckResult>({
    url: `/bastion/hosts/${uuid}/check`,
    method: "POST",
  });
}

/** 读取主机已托管的私钥口令（后端解密回传，供复制；未设置返回空串） */
export function getBastionHostPassphrase(uuid: string) {
  return request<{ passphrase: string }>({
    url: `/bastion/hosts/${uuid}/passphrase`,
    method: "GET",
  });
}

/**
 * 表单连通性检测（保存前实测，不落库）
 *
 * 编辑模式凭据留空时携带 id，后端回退使用已托管凭据检测（需安全码门禁）。
 */
export function checkBastionHostForm(data: BastionHostFormCheckPayload) {
  return request<BastionCheckResult>({
    url: "/bastion/hosts/check",
    method: "POST",
    data,
  });
}

/**
 * 签发一次性连接票据（需安全码门禁），用于新标签页 WebSocket 终端
 *
 * 主机未托管凭据时，需在 payload 中携带本次连接临时输入的凭据（不落库）。
 */
export function connectBastionHost(
  uuid: string,
  payload?: BastionConnectPayload,
) {
  return request<BastionConnectTicket>({
    url: `/bastion/hosts/${uuid}/connect`,
    method: "POST",
    data: payload ?? {},
  });
}

/**
 * 本机私钥列表（面板所在机器的 ~/.ssh）
 *
 * 用于「本机已做好免密」的场景：新增主机时直接选一个私钥文件，
 * 不必再复制粘贴私钥内容。返回结果不含私钥明文。
 */
export function getBastionLocalKeys(user?: string) {
  return request<BastionLocalKeyList>({
    url: "/bastion/local-keys",
    method: "GET",
    params: user ? { user } : undefined,
  });
}

export function getBastionGroups() {
  return request<{ list: BastionGroup[] }>({
    url: "/bastion/groups",
    method: "GET",
  });
}

export function addBastionGroup(name: string) {
  return request<BastionGroup>({
    url: "/bastion/groups",
    method: "POST",
    data: { name },
  });
}

export function editBastionGroup(id: number, name: string) {
  return request<BastionGroup>({
    url: `/bastion/groups/${id}`,
    method: "PUT",
    data: { name },
  });
}

export function deleteBastionGroup(id: number) {
  return request<void>({
    url: `/bastion/groups/${id}`,
    method: "DELETE",
  });
}

export function getBastionSecurity() {
  return request<BastionSecurityState>({
    url: "/bastion/security",
    method: "GET",
  });
}

export function verifyBastionSecurity(code: string) {
  return request<{ verified: boolean }>({
    url: "/bastion/security/verify",
    method: "POST",
    data: { code },
  });
}

export function setBastionSecurity(
  code: string,
  options?: {
    /** 上行参数：原安全码（修改时必填），可选 */
    oldCode?: string;
    /** 上行参数：是否启用，可选 */
    enabled?: boolean;
  },
) {
  return request<{ enabled: boolean; updated_at: number }>({
    url: "/bastion/security/set",
    method: "POST",
    data: {
      code,
      old_code: options?.oldCode || "",
      enabled: options?.enabled !== false,
    },
  });
}

export function toggleBastionSecurity(enabled: boolean, code?: string) {
  return request<{ enabled: boolean; updated_at: number }>({
    url: "/bastion/security/toggle",
    method: "POST",
    data: { enabled, code: code || "" },
  });
}
