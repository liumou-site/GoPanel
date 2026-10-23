/**
 * 宿主机 Web 终端与安全码接口
 *
 * 从 api/ssh.ts 拆出：终端的准入有两套并列通道（IP 白名单 / 安全码），
 * 接口与其余 SSH 管理动作（密钥、白名单、守护）没有耦合。
 */
import { request } from "@/api/client";
import type { SSHTerminalSecuritySetParams } from "@/types/ssh/request";
import type {
  SSHHostTerminalTicket,
  SSHTerminalAccess,
  SSHTerminalSecurity,
} from "@/types/ssh/terminal";

/** 签发宿主机 Web 终端一次性票据（面板直接 fork PTY，不依赖 SSH 服务）
 *
 * 来源 IP 不在白名单时，body 内携带安全码走「安全码准入」通道；
 * 本会话已通过校验时无需重复提交（后端 30 分钟内免输）。
 */
export function createHostTerminalTicket(securityCode?: string) {
  return request<SSHHostTerminalTicket>({
    url: "/ssh/terminal_ticket",
    method: "POST",
    data: securityCode ? { code: securityCode } : {},
  });
}

/** 查询宿主机终端访问管控信息（准入状态、[terminal] allow_ips 名单与安全码状态） */
export function fetchTerminalAccess() {
  return request<SSHTerminalAccess>({
    url: "/ssh/terminal_access",
    method: "GET",
  });
}

/** 查询宿主机终端安全码状态（是否已设置 / 本会话是否已通过校验） */
export function fetchTerminalSecurity() {
  return request<SSHTerminalSecurity>({
    url: "/ssh/terminal_security",
    method: "GET",
  });
}

/** 校验宿主机终端安全码（通过后本会话 30 分钟内免重复输入） */
export function verifyTerminalSecurity(code: string) {
  return request<SSHTerminalSecurity>({
    url: "/ssh/terminal_security/verify",
    method: "POST",
    data: { code },
  });
}

/** 设置/修改宿主机终端安全码（已设置过时需携带旧安全码） */
export function setTerminalSecurity(params: SSHTerminalSecuritySetParams) {
  return request<SSHTerminalSecurity>({
    url: "/ssh/terminal_security",
    method: "POST",
    data: params,
  });
}
