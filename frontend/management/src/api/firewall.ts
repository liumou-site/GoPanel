/** 操作系统防火墙管理 API（firewalld / ufw / nftables / iptables） */

import { request } from "@/api/client";
import type {
  FirewallRuleForm,
  FirewallRuleQuery,
  PortForwardForm,
  PortForwardQuery,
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

/**
 * 节点前缀：空串表示本机。
 *
 * 综合视图（全部节点）下拦截器不改写 URL，聚合与按行写操作必须显式带节点前缀；
 * 单节点模式直接调用不带前缀的方法即可（拦截器统一补 /node/<uuid>）。
 */
function nodePrefix(nodeUuid?: string): string {
  return nodeUuid ? `/node/${nodeUuid}` : "";
}

export function getFirewallStatus(backend?: string, nodeUuid?: string) {
  return request<FirewallStatusResult>({
    url: `${nodePrefix(nodeUuid)}/firewall/status`,
    method: "GET",
    params: backend ? { backend } : undefined,
  });
}

/** 指定节点的防火墙状态（综合视图下按节点校验可写性用） */
export function getFirewallStatusAt(nodeUuid: string, backend?: string) {
  return getFirewallStatus(backend, nodeUuid);
}

/** 规则列表（可按方向 / 动作 / 协议 / 端口 / 来源 / 关键字筛选，分页） */
export function getFirewallRules(params: FirewallRuleQuery, nodeUuid?: string) {
  return request<FirewallRuleListResult>({
    url: `${nodePrefix(nodeUuid)}/firewall/rules`,
    method: "GET",
    params,
  });
}

/** 指定节点的规则列表（综合视图聚合用；size=-1 拉全量） */
export function getFirewallRulesAt(
  nodeUuid: string,
  params: FirewallRuleQuery,
) {
  return getFirewallRules(params, nodeUuid);
}

/** 检查现有规则列表（只读）：重复规则 / 宽放行 / 永不生效的规则 */
export function checkFirewallRules(
  params: FirewallRuleQuery,
  nodeUuid?: string,
) {
  return request<FirewallRuleCheckResult>({
    url: `${nodePrefix(nodeUuid)}/firewall/rules/check`,
    method: "GET",
    params,
  });
}

/** 指定节点的规则体检（综合视图下按节点筛选值执行） */
export function checkFirewallRulesAt(
  nodeUuid: string,
  params: FirewallRuleQuery,
) {
  return checkFirewallRules(params, nodeUuid);
}

export function addFirewallRule(data: FirewallRuleForm, nodeUuid?: string) {
  return request<void>({
    url: `${nodePrefix(nodeUuid)}/firewall/rules`,
    method: "POST",
    data,
  });
}

/** 在指定节点新增规则（综合视图下按所选节点提交） */
export function addFirewallRuleAt(nodeUuid: string, data: FirewallRuleForm) {
  return addFirewallRule(data, nodeUuid);
}

export function deleteFirewallRule(rule: FirewallRule, nodeUuid?: string) {
  return request<void>({
    url: `${nodePrefix(nodeUuid)}/firewall/rules`,
    method: "DELETE",
    data: rule,
  });
}

/** 在规则所属节点删除（综合视图下按行节点执行） */
export function deleteFirewallRuleAt(nodeUuid: string, rule: FirewallRule) {
  return deleteFirewallRule(rule, nodeUuid);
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

export function getForwardStatus(nodeUuid?: string) {
  return request<{ status: ForwardStatus }>({
    url: `${nodePrefix(nodeUuid)}/firewall/forwards/status`,
    method: "GET",
  });
}

/** 指定节点的转发引擎状态（综合视图下按节点校验 socat 可用性） */
export function getForwardStatusAt(nodeUuid: string) {
  return getForwardStatus(nodeUuid);
}

export function getPortForwards(params?: PortForwardQuery, nodeUuid?: string) {
  return request<PortForwardListResult>({
    url: `${nodePrefix(nodeUuid)}/firewall/forwards`,
    method: "GET",
    params,
  });
}

/** 指定节点的转发规则列表（综合视图聚合用；size=-1 拉全量） */
export function getPortForwardsAt(nodeUuid: string, params?: PortForwardQuery) {
  return getPortForwards(params, nodeUuid);
}

export function addPortForward(data: PortForwardForm, nodeUuid?: string) {
  return request<void>({
    url: `${nodePrefix(nodeUuid)}/firewall/forwards`,
    method: "POST",
    data,
  });
}

/** 在指定节点新增转发规则（综合视图下按所选节点提交） */
export function addPortForwardAt(nodeUuid: string, data: PortForwardForm) {
  return addPortForward(data, nodeUuid);
}

/** 删除端口转发（停止运行态并删除存档） */
export function deletePortForward(id: string, nodeUuid?: string) {
  return request<void>({
    url: `${nodePrefix(nodeUuid)}/firewall/forwards`,
    method: "DELETE",
    data: { id },
  });
}

/** 在规则所属节点删除转发规则（综合视图下按行节点执行） */
export function deletePortForwardAt(nodeUuid: string, id: string) {
  return deletePortForward(id, nodeUuid);
}

/** 启停一条端口转发（action: start/stop） */
export function operatePortForward(
  id: string,
  action: "start" | "stop",
  nodeUuid?: string,
) {
  return request<void>({
    url: `${nodePrefix(nodeUuid)}/firewall/forwards/operate`,
    method: "POST",
    data: { id, action },
  });
}

/** 在规则所属节点启停转发规则（综合视图下按行节点执行） */
export function operatePortForwardAt(
  nodeUuid: string,
  id: string,
  action: "start" | "stop",
) {
  return operatePortForward(id, action, nodeUuid);
}
