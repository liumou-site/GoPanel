/** Docker 页 — Kiri 引擎专属配置（仅 Kiri 模式下可见） */

export interface KiriConfig {
  /** 镜像源列表（~/.kiri/daemon.json 的 registry-mirrors） */
  registry_mirrors: string[];
  /** 允许明文 HTTP 的仓库地址或网段（insecure-registries） */
  insecure_registries: string[];
  /** 面板实际读写的配置路径 */
  path: string;
}

export interface SaveKiriConfigParams {
  registry_mirrors: string[];
  insecure_registries: string[];
}
