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
}

/** 可清理镜像候选 */
export interface DockerImageCleanItem {
  /** 下行数据：镜像ID */
  id: string;
  /** 下行数据：镜像标签列表，可选 */
  tags?: string[];
  /** 下行数据：镜像大小（字节） */
  size_bytes: number;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

/** 批量清理镜像结果 */
export interface DockerImageCleanResult {
  /** 下行数据：成功删除数 */
  deleted: number;
  /** 下行数据：失败数 */
  failed: number;
  /** 下行数据：失败错误列表 */
  errors: string[];
}

/** 网络 / 卷清理对象类型 */
export type DockerInfraCleanKind = "network" | "volume";

/** 可清理网络 / 卷候选 */
export interface DockerInfraCleanItem {
  /** 下行数据：删除标识（网络为 ID，卷为名称） */
  id: string;
  /** 下行数据：名称 */
  name: string;
  /** 下行数据：驱动类型 */
  driver: string;
  /** 下行数据：作用域（local/swarm/global） */
  scope: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：磁盘占用（字节，卷可用，未知为 -1） */
  size_bytes: number;
  /** 下行数据：宿主机挂载点（仅卷） */
  mountpoint: string;
}

/** 批量清理网络 / 卷结果 */
export interface DockerInfraCleanResult {
  /** 下行数据：成功删除数 */
  deleted: number;
  /** 下行数据：失败数 */
  failed: number;
  /** 下行数据：失败错误列表 */
  errors: string[];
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
}

export interface DockerVolumeItem {
  /** 下行数据：卷名 */
  name: string;
  /** 下行数据：驱动类型 */
  driver: string;
  /** 下行数据：挂载点路径 */
  mountpoint: string;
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
  /** 下行数据：镜像占用大小（字节） */
  images_size: number;
  /** 下行数据：容器占用大小（字节） */
  containers_size: number;
  /** 下行数据：卷占用大小（字节） */
  volumes_size: number;
  /** 下行数据：构建缓存大小（字节） */
  build_cache_size: number;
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

/** 编排项目 .env 环境变量视图（项目级，直接读写同目录 .env 文件） */
export interface DockerComposeEnv {
  /** 下行数据：项目名 */
  name: string;
  /** 编排目录（宿主机路径） */
  dir: string;
  /** .env 文件（宿主机路径） */
  env_path: string;
  /** .env 是否存在 */
  exists: boolean;
  /** .env 文件内容（KEY=VALUE 文本，明文） */
  content: string;
  /** 脱敏模板文件名（.env.example，与 .env 同目录） */
  example: string;
}

/** 编排目录浏览条目 */
export interface DockerComposeDirEntry {
  /** 下行数据：条目名 */
  name: string;
  /** 下行数据：是否为目录 */
  is_dir: boolean;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：权限模式文本 */
  mode: string;
  /** 下行数据：修改时间文本 */
  mod_time: string;
}

/** 编排目录浏览视图 */
export interface DockerComposeDir {
  /** 下行数据：项目名 */
  name: string;
  /** 当前所在子目录（相对项目目录，根为 ""） */
  dir: string;
  /** 下行数据：条目列表 */
  entries: DockerComposeDirEntry[];
}

/** 编排目录下文件内容视图（只读查看） */
export interface DockerComposeFileView {
  /** 下行数据：文件名 */
  name: string;
  /** 下行数据：相对项目目录路径 */
  sub_path: string;
  /** 下行数据：大小（字节） */
  size: number;
  /** 下行数据：文件内容 */
  content: string;
}

/** 容器终端一次性票据 */
export interface DockerTerminalTicket {
  /** 下行数据：一次性票据 */
  ticket: string;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：过期时间（Unix 秒） */
  expires_at: number;
}

/** Docker 守护进程重启结果 */
export interface DockerDaemonRestartResult {
  /** 是否已重启并恢复就绪 */
  restarted: boolean;
  /** 重启耗时（秒，含等待 API 恢复） */
  elapsed_seconds: number;
}

/** Docker 守护进程配置（daemon.json） */
export interface DockerDaemonConfig {
  /** 下行数据：镜像加速器地址列表 */
  "registry-mirrors": string[];
  /** 下行数据：cgroup 驱动 */
  "cgroup-driver": string;
  /** 下行数据：是否启用 iptables */
  iptables: boolean;
  /** 下行数据：是否开启 live-restore */
  "live-restore": boolean;
  /** 下行数据：单容器日志上限，可选 */
  "log-max-size"?: string;
  /** 下行数据：日志文件个数，可选 */
  "log-max-file"?: number;
  /** 下行数据：数据根目录，可选 */
  "data-root"?: string;
}

/** 导入镜像（上传 docker save 导出的 tar/tar.gz 归档）结果 */
export interface DockerImageImportResult {
  /** 本次载入的镜像引用（如 nginx:latest） */
  loaded: string[];
  /** Docker 引擎原始输出 */
  output: string;
}
