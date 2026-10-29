/**
 * 仪表盘数据 API
 *
 * 首页聚合：
 * - /dashboard/summary 提供面板实际业务资源统计（反向代理、SSL 证书、
 *   上游组、主机节点、堡垒机主机、DNS 账号、已安装应用）；
 * - /upgrade/about 提供版本/构建信息。
 */
import { request } from "./client";
import type {
  DashboardCheckSummary,
  DashboardData,
  DashboardSummary,
} from "@/types/dashboard/response";
import type { AboutInfo } from "@/types/upgrade/response";

export function getDashboard(): Promise<DashboardData> {
  return Promise.all([
    request<DashboardSummary>({ url: "/dashboard/summary" }),
    request<AboutInfo>({ url: "/upgrade/about" }),
  ]).then(([summary, about]) => ({
    summary,
    buildInfo: {
      Number: about.version,
      Label: about.package,
      Package: about.package,
      BuildOS: about.os,
      BuildArch: about.arch,
    },
  }));
}

/**
 * 首页体检总分卡片数据。
 *
 * 单独一个端点而不是并进 /dashboard/summary：summary 每次刷新首页都会调，
 * 而体检要真去采集各节点（本机读 30 秒缓存、受管节点走 agent 反代），
 * 合在一起会让整个首页跟着体检变慢。卡片自己按需加载、单独失败。
 */
export function getDashboardCheck(): Promise<DashboardCheckSummary> {
  return request<DashboardCheckSummary>({ url: "/dashboard/check" });
}
