/** 统计站公开接口（只读聚合，无需登录） */

import { request } from "./client";
import type {
  AppRank,
  ArchRank,
  Overview,
  PagedRank,
  RepoStats,
  TrendPoint,
  VersionRank,
} from "@/types";

/** 统计概览 */
export function getOverview() {
  return request<Overview>({ url: "/statistics/overview", method: "GET" });
}

/** 版本号分布（分页；主页默认第一页 = Top 10） */
export function getVersionsPaged(page = 1, pageSize = 10) {
  return request<PagedRank<VersionRank>>({
    url: "/statistics/versions",
    method: "GET",
    params: { page, page_size: pageSize },
  });
}

/** 架构分布（分页；主页默认第一页 = Top 10） */
export function getArchsPaged(page = 1, pageSize = 10) {
  return request<PagedRank<ArchRank>>({
    url: "/statistics/archs",
    method: "GET",
    params: { page, page_size: pageSize },
  });
}

/** 应用安装次数排行（分页；主页默认第一页 = Top 10） */
export function getAppsPaged(page = 1, pageSize = 10) {
  return request<PagedRank<AppRank>>({
    url: "/statistics/apps",
    method: "GET",
    params: { page, page_size: pageSize },
  });
}

/** 新增安装趋势 */
export function getTrend(days = 30) {
  return request<TrendPoint[]>({
    url: "/statistics/trend",
    method: "GET",
    params: { days },
  });
}

/** CNB / GitHub 仓库收藏与 Fork 数量及趋势 */
export function getRepoStats(days = 30) {
  return request<RepoStats[]>({
    url: "/statistics/repos",
    method: "GET",
    params: { days },
  });
}
