/** 操作系统防火墙管理 API（firewalld / ufw / nftables / iptables） */

import { request } from "@/api/client";
import type {
  FirewallRuleForm,
  FirewallRuleQuery,
  PortForwardForm,
} from "@/types/firewall/request";
import type {
  FirewallBackendOption,
  FirewallRule,
  FirewallRuleCheckResult,
  FirewallRuleListResult,
  FirewallStatusResult,
  ForwardStatus,
  PortForwardListResult,
} from "@/types/firewall/response";

export function getFirewallStatus(backend?: string) {
  return request<FirewallStatusResult>({
    url: "/firewall/status",
    method: "GET",
    params: backend ? { backend } : undefined,
  });
}

/** 规则列表（可按方向 / 动作 / 协议 / 端口 / 来源 / 关键字筛选） */
export function getFirewallRules(params: FirewallRuleQuery) {
  return request<FirewallRuleListResult>({
    url: "/firewall/rules",
    method: "GET",
    params,
  });
}

/** 检查现有规则列表（只读）：重复规则 / 宽放行 / 永不生效的规则 */
export function checkFirewallRules(params: FirewallRuleQuery) {
  return request<FirewallRuleCheckResult>({
    url: "/firewall/rules/check",
    method: "GET",
    params,
  });
}

export function addFirewallRule(data: FirewallRuleForm) {
  return request<void>({
    url: "/firewall/rules",
    method: "POST",
    data,
  });
}

export function deleteFirewallRule(rule: FirewallRule) {
  return request<void>({
    url: "/firewall/rules",
    method: "DELETE",
    data: rule,
  });
}

export function toggleFirewall(
  action: "enable" | "disable" | "restart",
  backend?: string,
) {
  return request<void>({
    url: "/firewall/toggle",
    method: "POST",
    params: backend ? { action, backend } : { action },
  });
}

export function getFirewallBackends() {
  return request<{ list: FirewallBackendOption[] }>({
    url: "/firewall/backends",
    method: "GET",
  });
}

/* ============ 端口转发（socat 引擎：每条规则一个进程 / systemd unit） ============ */

export function getForwardStatus() {
  return request<{ status: ForwardStatus }>({
    url: "/firewall/forwards/status",
    method: "GET",
  });
}

export function getPortForwards() {
  return request<PortForwardListResult>({
    url: "/firewall/forwards",
    method: "GET",
  });
}

export function addPortForward(data: PortForwardForm) {
  return request<void>({
    url: "/firewall/forwards",
    method: "POST",
    data,
  });
}

/** 删除端口转发（停止运行态并删除存档） */
export function deletePortForward(id: string) {
  return request<void>({
    url: "/firewall/forwards",
    method: "DELETE",
    data: { id },
  });
}

/** 启停一条端口转发（action: start/stop） */
export function operatePortForward(id: string, action: "start" | "stop") {
  return request<void>({
    url: "/firewall/forwards/operate",
    method: "POST",
    data: { id, action },
  });
}
