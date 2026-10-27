/** 统计站公开接口（只读聚合，无需登录） */

import { request } from "./client";
import type {
  AppRank,
  ArchRank,
  Overview,
  TrendPoint,
  VersionRank,
} from "@/types";

/** 统计概览 */
export function getOverview() {
  return request<Overview>({ url: "/statistics/overview", method: "GET" });
}

/** 版本号分布 */
export function getVersions(limit = 10) {
  return request<VersionRank[]>({
    url: "/statistics/versions",
    method: "GET",
    params: { limit },
  });
}

/** 架构分布 */
export function getArchs(limit = 10) {
  return request<ArchRank[]>({
    url: "/statistics/archs",
    method: "GET",
    params: { limit },
  });
}

/** 应用安装次数排行 */
export function getAppRank(limit = 20) {
  return request<AppRank[]>({
    url: "/statistics/apps",
    method: "GET",
    params: { limit },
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
