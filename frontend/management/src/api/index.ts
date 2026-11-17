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
  return Promise.all([getDashboardSummary(), getAboutInfo()]).then(
    ([summary, about]) => toDashboardData(summary, about),
  );
}

/**
 * 首页资源统计（可指定节点）。
 *
 * nodeUuid 为空表示本机；非空时显式走反代前缀，供综合视图并行累加各节点，
 * 不依赖全局「当前节点」（综合视图下拦截器不改写 URL）。
 */
export function getDashboardSummary(nodeUuid = ""): Promise<DashboardSummary> {
  return request<DashboardSummary>({
    url: nodeUuid
      ? `/node/${encodeURIComponent(nodeUuid)}/dashboard/summary`
      : "/dashboard/summary",
  });
}

/** 版本/构建信息（面板自身域，恒定读本机） */
export function getAboutInfo(): Promise<AboutInfo> {
  return request<AboutInfo>({ url: "/upgrade/about" });
}

/** 把资源统计与版本信息装成首页数据 */
export function toDashboardData(
  summary: DashboardSummary,
  about: AboutInfo,
): DashboardData {
  return {
    summary,
    buildInfo: {
      Number: about.version,
      Label: about.package,
      Package: about.package,
      BuildOS: about.os,
      BuildArch: about.arch,
    },
  };
}

/**
 * 首页体检总分卡片数据。
 *
 * 单独一个端点而不是并进 /dashboard/summary：summary 每次刷新首页都会调，
 * 而体检要真去采集各节点（本机读 30 秒缓存、受管节点走 agent 反代），
 * 合在一起会让整个首页跟着体检变慢。卡片自己按需加载、单独失败。
 *
 * 该接口默认返回**上一次体检结果**（服务端快照 + collected_at），不触发采集：
 * 进首页不该等于做一次体检，需要最新结论时调 refreshDashboardCheck()。
 */
export function getDashboardCheck(): Promise<DashboardCheckSummary> {
  return request<DashboardCheckSummary>({ url: "/dashboard/check" });
}

/** 首页「重新体检」：强制采集并更新快照，返回最新结果与完成时间 */
export function refreshDashboardCheck(): Promise<DashboardCheckSummary> {
  return request<DashboardCheckSummary>({
    url: "/dashboard/check",
    method: "POST",
  });
}
