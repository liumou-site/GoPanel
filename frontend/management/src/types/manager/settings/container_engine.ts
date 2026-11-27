/** 系统设置 — 容器引擎（Docker / Kiri / Podman）相关类型 */

/** 支持的容器引擎类型 */
export type ContainerEngineKind = "docker" | "kiri" | "podman";

/** 已保存的容器引擎设置 */
export interface ContainerEngineSettings {
  endpoint: string;
  kind: ContainerEngineKind;
  updated_at: number;
  /** 用户是否已显式选择默认引擎（存在保存记录即为 true） */
  user_selected: boolean;
}

/** 本机探测到的引擎候选（多引擎选择列表项） */
export interface EngineCandidate {
  kind: ContainerEngineKind;
  label: string;
  endpoint: string;
  /** 端点所属宿主用户（rootless Podman / 用户态 Kiri；系统级端点为 root） */
  owner?: string;
  /** 端点 socket / 地址是否存在（tcp 端点不做存在性检查，恒为 true） */
  exists: boolean;
  /** 当前面板用户能否连上该端点（普通用户访问 root socket 时为 false） */
  accessible: boolean;
  /** 端点可连但不可用于跑容器的原因（如 Linux 用户态 Kiri 需要 root） */
  restricted_reason?: string;
}

/** 设置页总览：已保存设置 + 本机引擎候选 + 是否需要显式选择 */
export interface ContainerEngineOverview extends ContainerEngineSettings {
  engines: EngineCandidate[];
  /** 检测到多个引擎且尚未显式选择；为 true 时容器接口拒绝服务 */
  requires_choice: boolean;
}

/** 保存容器引擎设置参数；endpoint 留空恢复默认 Docker 端点 */
export interface SaveContainerEngineParams {
  endpoint: string;
  kind?: ContainerEngineKind;
}

/** 一次引擎连通性探测的结果 */
export interface ContainerEngineProbe {
  endpoint: string;
  kind: string;
  /** 端点所属宿主用户（rootless Podman / 用户态 Kiri） */
  owner?: string;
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
