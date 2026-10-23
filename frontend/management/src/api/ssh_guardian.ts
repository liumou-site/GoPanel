/**
 * SSH 守护（面板内置守护模块）接口
 *
 * 从 api/ssh.ts 拆出：守护有 6 个动作端点、自成一组，混在 SSH 主文件里
 * 只会把「本机 SSH 状态 / 密钥 / 白名单」的主线淹没。
 */
import { request } from "@/api/client";
import type { SSHGuardianParams } from "@/types/ssh/request";
import type {
  SSHGuardianStatus,
  SSHGuardianValidateResult,
} from "@/types/ssh/guardian";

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
