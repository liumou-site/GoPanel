export interface DockerContainerItem {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：镜像 */
  image: string;
  /** 下行数据：容器状态（running/exited 等） */
  state: string;
  /** 下行数据：详细状态文本 */
  status: string;
  /** 下行数据：端口映射列表，可选 */
  ports?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：容器所属引擎类型（docker / kiri / podman / nerdctl），多引擎聚合时返回 */
  engine?: string;
  /** 下行数据：容器所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri） */
  owner?: string;
  /** 下行数据：是否已开启“禁止主动出站”（仅 Docker bridge 容器支持） */
  egress_blocked: boolean;
}
/** 聚合列表里本轮不可达的引擎端点（多引擎聚合时部分引擎失败不算整体失败，但要显式告知） */
export interface DockerDegradedEngine {
  /** 下行数据：端点地址 */
  endpoint: string;
  /** 下行数据：引擎类型（docker / kiri / podman / nerdctl） */
  kind: string;
  /** 下行数据：端点所属宿主用户（可空） */
  owner?: string;
  /** 下行数据：不可达原因 */
  reason: string;
}
/** 容器聚合列表响应：items 为聚合后的容器，degraded 为本轮不可达的引擎端点 */
export interface DockerContainerListResult {
  items: DockerContainerItem[];
  degraded?: DockerDegradedEngine[];
}
export interface DockerImageItem {
  /** 下行数据：镜像ID */
  id: string;
  /** 下行数据：镜像标签列表，可选 */
  tags?: string[];
  /** 下行数据：镜像大小（字节） */
  size_bytes: number;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：镜像所属引擎类型（docker / kiri / podman / nerdctl），聚合列表返回 */
  engine?: string;
  /** 下行数据：镜像所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri） */
  owner?: string;
  /** 下行数据：镜像所属引擎端点；删除/详情/更新按它路由 */
  endpoint?: string;
}

/** 镜像更新检测结果（本地与远端 manifest 摘要对比） */
export interface DockerImageUpdateCheck {
  /** 下行数据：镜像ID */
  id: string;
  /** 下行数据：检测引用（本地首个有效标签，无标签为空） */
  ref: string;
  /** 下行数据：远端摘要与本地不一致（可更新） */
  has_update: boolean;
  /** 下行数据：本地 manifest 摘要（sha256:…） */
  local_digest: string;
  /** 下行数据：远端 manifest 摘要（sha256:…） */
  remote_digest: string;
  /** 下行数据：无法检测 / 检测失败原因（检测成功时为空） */
  reason: string;
  /** 下行数据：检测所在引擎类型，聚合列表分组检测时返回 */
  engine?: string;
  /** 下行数据：检测所在引擎端点宿主用户 */
  owner?: string;
  /** 下行数据：检测所在引擎端点；与镜像行 endpoint 对应 */
  endpoint?: string;
}

/** 可清理镜像候选 */
export interface DockerImageCleanItem {
  /** 下行数据：镜像ID */
  id: string;
  /** 下行数据：镜像标签列表，可选 */
  tags?: string[];
  /** 下行数据：独占大小（字节）—— 分层存储下删掉它就回收的部分 */
  size_bytes: number;
  /** 下行数据：累计层大小（字节）—— 各层相加（含共享层），即 docker images 的 SIZE */
  size_total_bytes: number;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

/** 清理后台任务创建结果（镜像 / 容器 / 网络 / 卷通用） */
export interface DockerCleanTaskResult {
  /** 下行数据：后台任务 ID（供进度弹窗与任务中心轮询） */
  task_id: string;
}

/** 清理对象类型：container 停止的容器 / network 网络 / volume 卷 */
export type DockerInfraCleanKind = "container" | "network" | "volume";

/** 可清理容器 / 网络 / 卷候选 */
export interface DockerInfraCleanItem {
  /** 下行数据：删除标识（容器/网络为 ID，卷为名称） */
  id: string;
  /** 下行数据：名称 */
  name: string;
  /** 下行数据：驱动类型（容器为空） */
  driver: string;
  /** 下行数据：作用域（local/swarm/global，容器为空） */
  scope: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：磁盘占用（字节，卷可用，未知为 -1） */
  size_bytes: number;
  /** 下行数据：宿主机挂载点（仅卷） */
  mountpoint: string;
  /** 下行数据：镜像（仅容器） */
  image?: string;
  /** 下行数据：容器状态（仅容器：exited / created / dead） */
  status?: string;
}

export interface DockerNetworkItem {
  /** 下行数据：网络ID */
  id: string;
  /** 下行数据：网络名 */
  name: string;
  /** 下行数据：驱动类型（bridge/host 等） */
  driver: string;
  /** 下行数据：作用域（local/swarm） */
  scope: string;
  /** 下行数据：IPAM 子网（CIDR 列表，空表示由 Docker 自动分配网段） */
  subnets?: string[];
  /** 下行数据：是否启用 IPv4 */
  ipv4: boolean;
  /** 下行数据：是否启用 IPv6 */
  ipv6: boolean;
  /** 下行数据：是否仅允许内部互联 */
  internal: boolean;
  /** 下行数据：是否允许手动接入（swarm 语义） */
  attachable: boolean;
  /** 下行数据：是否 Docker 自带网络（bridge/host/none），不可删除 */
  builtin: boolean;
  /** 下行数据：已接入容器数（-1 表示统计不可用） */
  container_count: number;
  /** 下行数据：创建时间（RFC3339，未提供时为空） */
  created: string;
}

export interface DockerVolumeItem {
  /** 下行数据：卷名 */
  name: string;
  /** 下行数据：驱动类型 */
  driver: string;
  /** 下行数据：挂载点路径 */
  mountpoint: string;
  /** 下行数据：创建时间（RFC3339，未提供时为空） */
  created_at: string;
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：占用空间（字节，-1 表示未统计） */
  size_bytes: number;
  /** 下行数据：引用容器数（-1 表示未统计） */
  ref_count: number;
  /** 下行数据：是否正被容器引用（in_use_known 为 false 时无意义） */
  in_use: boolean;
  /** 下行数据：使用状态是否有依据（容器挂载与 system df 都没取到时为 false，状态显示「未知」） */
  in_use_known?: boolean;
}

export interface DockerSystemInfo {
  /** 下行数据：Docker 版本 */
  version: string;
  /** 下行数据：API 版本 */
  api_version: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：架构 */
  arch: string;
  /** 下行数据：容器总数 */
  containers_total: number;
  /** 下行数据：运行中容器数 */
  containers_running: number;
  /** 下行数据：暂停容器数 */
  containers_paused: number;
  /** 下行数据：已停止容器数 */
  containers_stopped: number;
  /** 下行数据：镜像数 */
  images: number;
  /** 下行数据：网络数 */
  networks: number;
  /** 下行数据：卷数 */
  volumes: number;
  /** 下行数据：cgroup 驱动 */
  cgroup_driver: string;
  /** 下行数据：Docker 数据根目录 */
  docker_root_dir: string;
  /** 下行数据：存储驱动 */
  storage_driver: string;
  /** 下行数据：镜像层真实占用（字节，分层存储去重后的内容库占用） */
  images_size: number;
  /** 下行数据：容器占用大小（字节） */
  containers_size: number;
  /** 下行数据：卷占用大小（字节） */
  volumes_size: number;
  /** 下行数据：构建缓存大小（字节） */
  build_cache_size: number;
  /** 下行数据：本地层内容库占用（字节，= 各镜像累计大小之和，含共享层） */
  layers_size: number;
  /** 下行数据：动态数据最近一次采集时间（毫秒），由内存缓存下发 */
  collected_at?: number;
}

/** Docker 构建缓存清理结果 */
export interface DockerBuildCachePruneResult {
  /** 下行数据：已删除的缓存记录数 */
  deleted: number;
  /** 下行数据：实际释放空间（字节） */
  reclaimed_bytes: number;
}

/** Compose 编排项目 */
export interface DockerComposeItem {
  /** 下行数据：项目名 */
  name: string;
  /** 下行数据：项目状态 running/stopped/partial */
  status: "running" | "stopped" | "partial";
  /** 下行数据：容器总数 */
  container_count: number;
  /** 下行数据：运行中容器数 */
  running_count: number;
  /** 下行数据：配置文件路径列表 */
  config_files: string[];
  /** 是否面板管理的编排（配置文件在面板工作目录内）：删除时可勾选一并删除编排目录 */
  is_managed: boolean;
  /** 下行数据：服务名列表 */
  services: string[];
  /** 下行数据：项目内最新容器的创建时间（Unix 秒；列表按此倒序） */
  created_at: number;
}

/** 容器资源使用率（百分比 + 悬浮详情原始计数） */
export interface DockerContainerStat {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：CPU 使用率（%） */
  cpu: number;
  /** 下行数据：内存使用率（%） */
  mem: number;
  /** 下行数据：容器累计 CPU 时间（纳秒） */
  cpu_total_usage: number;
  /** 下行数据：系统累计 CPU 时间（纳秒） */
  system_cpu: number;
  /** 下行数据：在线核心数 */
  cores: number;
  /** 下行数据：内存使用（字节） */
  mem_usage: number;
  /** 下行数据：缓存使用（字节） */
  mem_cache: number;
  /** 下行数据：内存限额（字节） */
  mem_limit: number;
}

/** 容器磁盘占用（按需查询） */
export interface DockerContainerSize {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：可写层大小（字节） */
  size_rw: number;
  /** 下行数据：含只读镜像层的总大小（字节） */
  size_rootfs: number;
}

// 编排 / 终端票据 / 守护进程类型已拆到独立文件（单文件 ≤ 300 行门禁，ISSUE #41）
// 此处原样转出，保持既有 `@/types/container/response` 导入路径可用
export type {
  DockerComposeEnv,
  DockerComposeDirEntry,
  DockerComposeDir,
  DockerComposeFileView,
  DockerTerminalTicket,
  DockerImageImportResult,
} from "./compose_daemon";
export type {
  DockerDaemonConfig,
  DockerDaemonStatus,
  DockerDaemonItemStatus,
  DockerStorageCapability,
  DockerStorageDriverOption,
} from "./daemon_config";
export type {
  DockerDaemonRestartResult,
  DockerDaemonRestartStep,
  DockerDaemonLogs,
  DockerMirrorSource,
  DockerMirrorSourceTag,
  DockerMirrorSourcesResult,
  DockerMirrorSourcesView,
} from "./daemon";
