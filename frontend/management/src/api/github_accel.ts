/** 系统设置 — 二进制应用 GitHub 加速 API */

import { request } from "@/api/client";
import type {
  GithubAccelProbeView,
  GithubAccelSettings,
  GithubAccelSiteView,
  GithubSiteInput,
  SaveGithubAccelParams,
} from "@/types/manager/settings/github_accel";

/** 读取 GitHub 加速设置 */
export function getGithubAccel() {
  return request<GithubAccelSettings>({
    url: "/manager/settings/github_accel",
    method: "GET",
  });
}

/** 保存 GitHub 加速设置（保存后旧测速缓存立即失效） */
export function saveGithubAccel(data: SaveGithubAccelParams) {
  return request<GithubAccelSettings>({
    url: "/manager/settings/github_accel",
    method: "POST",
    data,
  });
}

/** 主动测速：对所有候选节点并发 HEAD 探测 */
export function probeGithubAccel() {
  return request<GithubAccelProbeView>({
    url: "/manager/settings/github_accel/probe",
    method: "POST",
    data: {},
  });
}

/** 站点列表（内置 / 动态 / 自定义统一视图） */
export function getGithubSites() {
  return request<GithubAccelSiteView[]>({
    url: "/manager/settings/github_accel/sites",
    method: "GET",
  });
}

/** 新增自定义站点（创建后立即异步探测） */
export function createGithubSite(data: GithubSiteInput) {
  return request<{ uuid: string }>({
    url: "/manager/settings/github_accel/sites",
    method: "POST",
    data,
  });
}

/** 编辑自定义站点 */
export function updateGithubSite(uuid: string, data: GithubSiteInput) {
  return request<null>({
    url: `/manager/settings/github_accel/sites/${uuid}`,
    method: "PUT",
    data,
  });
}

/** 删除自定义站点 */
export function deleteGithubSite(uuid: string) {
  return request<null>({
    url: `/manager/settings/github_accel/sites/${uuid}`,
    method: "DELETE",
  });
}

/** 单站健康检测（同步） */
export function checkGithubSite(uuid: string) {
  return request<null>({
    url: `/manager/settings/github_accel/sites/${uuid}/check`,
    method: "POST",
    data: {},
  });
}

/** 全量健康检测并返回刷新后的站点视图 */
export function checkAllGithubSites() {
  return request<GithubAccelSiteView[]>({
    url: "/manager/settings/github_accel/check_all",
    method: "POST",
    data: {},
  });
}
