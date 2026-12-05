/** 应用商店 — 二进制应用 GitHub 加速类型 */

export interface GithubAccelSettings {
  enabled: boolean;
  mirror_api_url: string;
  mirrors: string[];
  probe_interval_minutes: number;
  download_timeout_seconds: number;
  race_download: boolean;
  updated_at?: number;
}

export interface SaveGithubAccelParams {
  enabled: boolean;
  mirror_api_url: string;
  mirrors: string[];
  probe_interval_minutes: number;
  download_timeout_seconds: number;
  race_download: boolean;
}

export interface MirrorProbeResult {
  name: string;
  prefix: string;
  latency_ms: number;
  reachable: boolean;
  error?: string;
}

export interface GithubAccelProbeView {
  target: string;
  results: MirrorProbeResult[];
}

/** 统一站点视图（内置 / 动态 / 自定义） */
export interface GithubAccelSiteView {
  uuid: string;
  name: string;
  prefix: string;
  /** builtin 内置镜像 / dynamic 动态节点 / custom 自定义站点 */
  source: "builtin" | "dynamic" | "custom";
  enabled: boolean;
  /** on 在线 / off 离线 / unknown 未检测 */
  online: "on" | "off" | "unknown";
  fail_count: number;
  last_check_at: number;
  latency_ms: number;
  error?: string;
}

/** 自定义站点新增 / 编辑入参 */
export interface GithubSiteInput {
  name: string;
  prefix: string;
  enabled?: boolean;
}
