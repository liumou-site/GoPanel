/** 系统设置 — 容器引擎（Docker / Kiri）相关类型 */

/** 已保存的容器引擎设置 */
export interface ContainerEngineSettings {
  endpoint: string;
  kind: "docker" | "kiri";
  updated_at: number;
}

/** 保存容器引擎设置参数；endpoint 留空恢复默认 Docker 端点 */
export interface SaveContainerEngineParams {
  endpoint: string;
  kind?: "docker" | "kiri";
}

/** 一次引擎连通性探测的结果 */
export interface ContainerEngineProbe {
  endpoint: string;
  kind: string;
  reachable: boolean;
  version?: string;
  api_version?: string;
  message?: string;
}

/** Docker 页顶部展示的运行时状态 */
export interface DockerRuntimeState extends ContainerEngineProbe {
  /** 是否允许 daemon.json 配置 / 安全重启 / 系统镜像源写入 */
  docker_only_capabilities: boolean;
}
