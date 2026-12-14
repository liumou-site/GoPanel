export interface DockerContainerItem {
  /** 下行数据：引擎侧容器 ID（Docker hash / LXC 名称） */
  id: string;
  /** 下行数据：面板数字 ID（LXC 从 100 自增，重命名不变） */
  container_id?: number;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：镜像 */
  image: string;
  /** 下行数据：容器状态（running/exited 等） */
  state: string;
  /** 下行数据：详细状态文本 */
  status: string;
  /** 下行数据：健康检查状态（healthy/unhealthy/starting） */
  health_status?: string;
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
  /** 下行数据：LXC 绑定的逻辑核数量（0 表示不限） */
  cpu_cores?: number;
  /** 下行数据：LXC 内存上限（字节，0 表示不限） */
  memory_bytes?: number;
  /** 下行数据：LXC swap 上限（字节，0 表示不限） */
  memory_swap_bytes?: number;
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

export type {
  DegradedTarget,
  DockerInfraCleanItem,
  DockerInfraCleanKind,
  DockerInfraCleanListResult,
  DockerNetworkItem,
  DockerNetworkListResult,
  DockerVolumeItem,
  DockerVolumeListResult,
} from "./infra";

/** 镜像同步任务的创建结果 */
export interface DockerImageSyncResult {
  task_id: string;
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
  /** 下行数据：项目所属引擎类型（docker / kiri / podman / nerdctl，多引擎聚合时返回） */
  engine?: string;
  /** 下行数据：项目所属引擎端点的宿主用户（rootless Podman / 用户态 Kiri） */
  owner?: string;
  /** 下行数据：项目所属引擎端点地址（操作时回传，同名项目跨引擎时区分） */
  endpoint?: string;
}

// 资源/网络统计与容器大小类型已拆到 stats.ts（单文件 ≤ 300 行门禁）
export type { DockerContainerStat, DockerContainerSize } from "./stats";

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
