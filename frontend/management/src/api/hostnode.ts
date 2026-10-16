/** 多主机节点管理 API，对应后端 /hostnode 与 /nodeagent REST 路由 */

import { request } from "@/api/client";
import type { HostNodeFormData, NodeAgentJoinData } from "@/types/host/request";
import type {
  HostNodeListResult,
  HostNodeMetricRange,
  HostNodeMetricSeries,
  HostNodeTokenResult,
  HostNodeUpgradeBatchResult,
  HostNodeUpgradeView,
  NodeAgentSelf,
  NodeConfigResult,
} from "@/types/host/response";
import type { HostOverview } from "@/types/system/response";

export function getHostNodeList(params: {
  page?: number;
  size?: number;
  /** 节点名称模糊匹配 */
  name?: string;
  /** 在线状态：online / offline / unknown */
  status?: string;
}) {
  return request<HostNodeListResult>({
    url: "/hostnode",
    method: "GET",
    params,
  });
}

/** 新增节点；响应里的 token 是节点接入令牌的唯一一次明文下发 */
export function addHostNode(data: HostNodeFormData) {
  return request<HostNodeTokenResult>({
    url: "/hostnode",
    method: "POST",
    data,
  });
}

export function editHostNode(uuid: string, data: HostNodeFormData) {
  return request<void>({
    url: `/hostnode/${uuid}`,
    method: "PUT",
    data,
  });
}

export function deleteHostNode(uuid: string) {
  return request<void>({
    url: `/hostnode/${uuid}`,
    method: "DELETE",
  });
}

export function checkHostNode(uuid: string) {
  return request<{ status: string }>({
    url: `/hostnode/${uuid}/check`,
    method: "POST",
  });
}

/** 重新签发节点令牌（重置后子节点需重新粘贴） */
export function resetHostNodeToken(uuid: string) {
  return request<HostNodeTokenResult>({
    url: `/hostnode/${uuid}/token`,
    method: "POST",
  });
}

export function pushHostNodeConfig(
  uuid: string,
  data: {
    /** 上行参数：配置类型 */
    type: string;
    /** 上行参数：配置名 */
    name: string;
    /** 上行参数：配置内容 */
    content: string;
  },
) {
  return request<NodeConfigResult>({
    url: `/hostnode/${uuid}/push`,
    method: "POST",
    data,
  });
}

/** 本机接入状态（子节点侧：本机是否已接入某台主节点） */
export function getNodeAgentSelf() {
  return request<NodeAgentSelf>({
    url: "/nodeagent/self",
    method: "GET",
  });
}

/** 保存本机接入信息（主节点地址 + 令牌）；与注册命令写同一份数据 */
export function joinNodeAgent(data: NodeAgentJoinData) {
  return request<void>({
    url: "/nodeagent/self",
    method: "PUT",
    data,
  });
}

/** 解除本机接入（本机不再接受任何主节点管理） */
export function leaveNodeAgent() {
  return request<void>({
    url: "/nodeagent/self",
    method: "DELETE",
  });
}

/** 节点历史性能指标（按区间分桶聚合，最多 240 个点） */
export function getHostNodeMetrics(uuid: string, range: HostNodeMetricRange) {
  return request<HostNodeMetricSeries>({
    url: `/hostnode/${uuid}/metrics`,
    method: "GET",
    params: { range },
  });
}

/**
 * 节点实时系统概览（环境 + 实时指标，经主节点反代到节点）。
 *
 * URL 直接写全 `/node/<uuid>/system/overview`，刻意不走全局节点前缀改写：
 * 「监控抽屉里看哪个节点」与「当前全局选中哪个节点」是两件独立的事，
 * 复用全局状态会导致抽屉里显示出错机器的数据。
 */
export function getNodeSystemOverview(uuid: string) {
  return request<HostOverview>({
    url: `/node/${uuid}/system/overview`,
    method: "GET",
  });
}

/** 查询单个节点的 Agent 升级状态（会真的去节点查一次发布源） */
export function getHostNodeUpgrade(uuid: string) {
  return request<HostNodeUpgradeView>({
    url: `/hostnode/${uuid}/upgrade`,
    method: "GET",
  });
}

/** 向单个节点下发升级指令；restart=true 时下载完成后自动重启生效 */
export function upgradeHostNode(uuid: string, restart: boolean) {
  return request<HostNodeUpgradeView>({
    url: `/hostnode/${uuid}/upgrade`,
    method: "POST",
    data: { restart },
  });
}

/** 批量检查全部在线节点的升级状态 */
export function checkAllHostNodeUpgrade() {
  return request<HostNodeUpgradeBatchResult>({
    url: "/hostnode/upgrade/check",
    method: "POST",
  });
}

/**
 * 批量下发升级指令。
 * uuids 为空表示由服务端自动挑选「在线且可升级」的节点。
 */
export function upgradeHostNodes(uuids: string[], restart: boolean) {
  return request<HostNodeUpgradeBatchResult>({
    url: "/hostnode/upgrade",
    method: "POST",
    data: { uuids, restart },
  });
}
