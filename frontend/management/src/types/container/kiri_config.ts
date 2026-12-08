/** Docker 页 — Kiri 引擎专属配置（仅 Kiri 模式下可见） */

/** Kiri 镜像拉取安全策略：strict 严格 / compatible 兼容自动放行跳转主机 */
export type KiriSecurityPolicy = "strict" | "compatible";

export interface KiriConfig {
  /** 镜像源列表（~/.kiri/daemon.json 的 registry-mirrors） */
  registry_mirrors: string[];
  /** 允许明文 HTTP 的仓库地址或网段（insecure-registries） */
  insecure_registries: string[];
  /** 面板保存的镜像拉取安全策略，Kiri 本身没有独立的安全策略字段 */
  security_policy: KiriSecurityPolicy;
  /** 面板实际读写的配置路径 */
  path: string;
}

export interface SaveKiriConfigParams {
  registry_mirrors: string[];
  insecure_registries: string[];
  /** 留空表示沿用当前策略 */
  security_policy?: KiriSecurityPolicy;
}
