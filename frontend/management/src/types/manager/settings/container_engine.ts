/** 容器管理 — 引擎（Docker / Kiri / Podman / nerdctl / LXC）相关类型 */

/** 支持的容器引擎类型 */
export type ContainerEngineKind =
  "docker" | "kiri" | "podman" | "nerdctl" | "lxc";

/** 已保存的容器引擎设置 */
export interface ContainerEngineSettings {
  endpoint: string;
  kind: ContainerEngineKind;
  updated_at: number;
  /** 用户是否已显式选择默认引擎（存在保存记录即为 true） */
  user_selected: boolean;
  /** 列表页默认展示的引擎；空数组/未设置表示全部（默认） */
  visible_engines?: ContainerEngineKind[];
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

/** 用户级（非 root）引擎纳管条目 */
export interface UserEngineEntry {
  kind: ContainerEngineKind;
  owner: string;
  endpoint: string;
}

/** 远程引擎 TLS / mTLS 配置（证书只传宿主机路径） */
export interface RemoteEngineTLS {
  enabled: boolean;
  ca_file?: string;
  cert_file?: string;
  key_file?: string;
  server_name?: string;
  insecure_skip_verify?: boolean;
}

/** 远程（tcp）引擎纳管条目 */
export interface RemoteEngineEntry {
  label: string;
  kind: ContainerEngineKind;
  endpoint: string;
  tls?: RemoteEngineTLS;
}

/** 设置页总览：已保存设置 + 引擎候选 + 是否需要显式选择 */
export interface ContainerEngineOverview extends ContainerEngineSettings {
  engines: EngineCandidate[];
  /** 检测到多个引擎且尚未显式选择；为 true 时容器接口拒绝服务 */
  requires_choice: boolean;
  /** 显式纳管的用户级 Kiri / Podman 引擎 */
  user_engines?: UserEngineEntry[];
  /** 显式纳管的远程 tcp 引擎 */
  remote_engines?: RemoteEngineEntry[];
}

/** 保存容器引擎设置参数；endpoint 留空恢复默认 Docker 端点 */
export interface SaveContainerEngineParams {
  endpoint: string;
  kind?: ContainerEngineKind;
  /** 列表页默认展示的引擎；空数组表示全部，未传表示不修改 */
  visible_engines?: ContainerEngineKind[];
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
  /** 是否具备 Docker 等价的镜像管理能力（LXC 为 false） */
  image_management?: boolean;
  /** 是否提供网络视图（LXC 也有：宿主机桥接口只读列表） */
  network_management?: boolean;
  /** 是否支持创建 / 删除 / 接入网络（LXC 为 false，桥由系统网络设置管理） */
  network_write?: boolean;
  /** 是否具备 Docker 等价的卷管理能力（LXC 为 false） */
  volume_management?: boolean;
  /** 是否具备 Docker 等价的 compose 编排能力（LXC 为 false） */
  compose_management?: boolean;
  /** 是否支持按 Docker 镜像语义创建容器（LXC 为 false） */
  container_create?: boolean;
  /** 是否支持 LXC 专用创建流程（选择模板镜像 → 预检 → 创建，仅 LXC 为 true） */
  lxc_container_create?: boolean;
  /** 是否支持容器导出 YAML / 文件归档（LXC 为 false） */
  container_export?: boolean;
  /** 是否支持按 Docker 语义清理非运行容器（LXC 为 false） */
  container_clean?: boolean;
  /** 是否支持 Docker Buildx 构建器管理（仅 Docker 引擎为 true） */
  builder_management?: boolean;
}
