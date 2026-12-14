/**
 * 防火墙规则的筛选口径与跨节点聚合（纯逻辑，供 useFirewallRules 复用）
 *
 * 从 hook 里拆出来的原因：筛选类型 / 参数拼装 / 逐节点拉取都是纯函数，
 * 与 React 状态无关；拆开后 hook 只保留状态编排，单文件行数可控。
 */
import { getFirewallRulesAt } from "@/api/firewall";
import type { FirewallRuleQuery } from "@/types/firewall/request";
import type { FirewallRule } from "@/types/firewall/response";

/** 规则筛选条件（空字符串 = 该维度不过滤） */
export interface RuleFilterValues {
  /** 方向 in/out */
  direction: string;
  /** 动作 allow/deny/reject */
  action: string;
  /** 协议 tcp/udp */
  protocol: string;
  /** 端口：单端口 / 列表 / 范围 */
  port: string;
  /** 来源地址：IP 或 CIDR 片段 */
  source: string;
  /** 关键字：端口 / IP / 表链 / 备注 / 原始文本 */
  keyword: string;
}

/** 筛选条件初值（全部为空 = 不过滤） */
export const EMPTY_RULE_FILTERS: RuleFilterValues = {
  direction: "",
  action: "",
  protocol: "",
  port: "",
  source: "",
  keyword: "",
};

/** 把界面筛选值转成接口查询参数（首尾空白去掉，空值不传） */
export function ruleParams(f: RuleFilterValues): FirewallRuleQuery {
  return {
    direction: f.direction || undefined,
    action: f.action || undefined,
    protocol: f.protocol || undefined,
    port: f.port.trim() || undefined,
    source: f.source.trim() || undefined,
    keyword: f.keyword.trim() || undefined,
  };
}

/** 单节点聚合结果 */
export interface NodeRules {
  /** 规则（已回填所属节点） */
  items: FirewallRule[];
  /** 该节点被剔除的 Docker 规则条数 */
  docker: number;
  /** 该节点是否拉取失败 */
  failed: boolean;
}

/**
 * 拉取单个节点的全部规则（size=-1 不分页）。
 *
 * 只有本机沿用当前探测到的实现（backend）；远端节点留空由各自探测——
 * 各机防火墙实现可能不同（firewalld / ufw / nftables / iptables）。
 * 单节点失败降级为空并标记，不阻断其他节点的汇总。
 */
export async function fetchNodeRules(
  uuid: string,
  name: string,
  filters: RuleFilterValues,
  backend?: string,
): Promise<NodeRules> {
  try {
    const res = await getFirewallRulesAt(uuid, {
      ...ruleParams(filters),
      backend: uuid ? undefined : backend || undefined,
      page: 1,
      size: -1,
      exclude_docker: true,
    });
    return {
      items: (res.items || []).map((item) => ({
        ...item,
        node_uuid: uuid,
        node_name: name,
      })),
      docker: res.docker_filtered || 0,
      failed: false,
    };
  } catch {
    return { items: [], docker: 0, failed: true };
  }
}

/** 按节点筛选综合视图的合并结果（undefined = 全部节点，'' = 本机） */
export function filterByNode(
  rows: FirewallRule[],
  nodeFilter?: string,
): FirewallRule[] {
  if (nodeFilter === undefined) return rows;
  return rows.filter((row) => (row.node_uuid || "") === nodeFilter);
}
