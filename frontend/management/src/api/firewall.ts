/** 操作系统防火墙管理 API（firewalld / ufw / nftables / iptables） */

import { request } from "@/api/client";
import type {
  FirewallRuleForm,
  PortForwardForm,
} from "@/types/firewall/request";
import type {
  FirewallBackendOption,
  FirewallRule,
  FirewallRuleCheckResult,
  FirewallRuleListResult,
  FirewallStatusResult,
  ForwardBackendOption,
  ForwardStatus,
  PortForward,
  PortForwardListResult,
} from "@/types/firewall/response";

export function getFirewallStatus(backend?: string) {
  return request<FirewallStatusResult>({
    url: "/firewall/status",
    method: "GET",
    params: backend ? { backend } : undefined,
  });
}

export function getFirewallRules(params: {
  /** 上行参数：后端实现，可选 */
  backend?: string;
  /** 上行参数：方向 in/out，可选 */
  direction?: string;
  /** 上行参数：关键字，可选 */
  keyword?: string;
}) {
  return request<FirewallRuleListResult>({
    url: "/firewall/rules",
    method: "GET",
    params,
  });
}

/** 检查现有规则列表（只读）：重复规则 / 宽放行 / 永不生效的规则 */
export function checkFirewallRules(params: {
  /** 上行参数：后端实现，可选 */
  backend?: string;
  /** 上行参数：方向 in/out，可选 */
  direction?: string;
  /** 上行参数：关键字，可选 */
  keyword?: string;
}) {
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

/* ============ 端口转发（独立后端：iptables / nftables） ============ */

export function getForwardStatus(backend?: string) {
  return request<{ status: ForwardStatus }>({
    url: "/firewall/forwards/status",
    method: "GET",
    params: backend ? { backend } : undefined,
  });
}

export function getPortForwards(backend?: string) {
  return request<PortForwardListResult>({
    url: "/firewall/forwards",
    method: "GET",
    params: backend ? { backend } : undefined,
  });
}

export function addPortForward(data: PortForwardForm) {
  return request<void>({
    url: "/firewall/forwards",
    method: "POST",
    data,
  });
}

export function deletePortForward(forward: PortForward, backend?: string) {
  return request<void>({
    url: "/firewall/forwards",
    method: "DELETE",
    params: backend ? { backend } : undefined,
    data: forward,
  });
}

export function getForwardBackends() {
  return request<{ list: ForwardBackendOption[] }>({
    url: "/firewall/forwards/backends",
    method: "GET",
  });
}
