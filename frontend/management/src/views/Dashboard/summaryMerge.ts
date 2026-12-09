/**
 * 首页资源统计的跨节点累加口径。
 *
 * 综合视图下每台节点各有一份 /dashboard/summary，累加即「全部节点资源合计」；
 * 计数为 0 的节点照常参与（不影响结果），单个节点请求失败由调用方丢弃该行。
 */
import type { DashboardSummary } from "@/types/dashboard/response";

/** 需要跨节点求和的数值字段（docker_available 是布尔，单独按「任一节点可用」合并） */
const NUMERIC_KEYS = [
  "proxies",
  "certificates",
  "expired_certificates",
  "upstreams",
  "backend_nodes",
  "backend_nodes_online",
  "backend_nodes_offline",
  "host_nodes",
  "host_nodes_online",
  "host_nodes_offline",
  "host_node_applies",
  "ssh_hosts",
  "dns_accounts",
  "dns_accounts_ok",
  "dns_accounts_fail",
  "databases",
  "app_databases",
  "installed_apps",
  "ai_platforms",
  "ai_accounts",
  "ai_accounts_ok",
  "ai_accounts_fail",
  "container_engines",
  "container_engines_up",
  "docker_containers",
  "docker_running",
  "docker_images",
] as const satisfies readonly (keyof DashboardSummary)[];

/** 合并多节点资源统计：数值求和、Docker 可用性取逻辑或 */
export function mergeDashboardSummaries(
  list: DashboardSummary[],
): DashboardSummary {
  const out: DashboardSummary = { ...list[0] };
  for (const key of NUMERIC_KEYS) {
    out[key] = list.reduce((sum, item) => sum + (item[key] ?? 0), 0);
  }
  out.docker_available = list.some((item) => item.docker_available);
  return out;
}
