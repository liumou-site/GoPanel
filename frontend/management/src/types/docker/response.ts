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

/** 容器资源使用率（百分比） */
export interface DockerContainerStat {
  /** 下行数据：容器ID */
  id: string;
  /** 下行数据：CPU 使用率（%） */
  cpu: number;
  /** 下行数据：内存使用率（%） */
  mem: number;
}

/** 容器 / 编排日志查询参数（REST 拉取与 WS 流共用，参考 1Panel 容器日志） */
export interface DockerLogQuery {
  /** 末尾行数（0 = 全部） */
  tail?: number;
  /** 起始时间：all/24h/4h/1h/10m、RFC3339 或 Unix 秒 */
  since?: string;
  /** 截止时间：RFC3339 或 Unix 秒 */
  until?: string;
  /** 是否显示守护进程时间戳 */
  timestamps?: boolean;
  /** 是否持续追踪（仅 WS 流生效） */
  follow?: boolean;
}

/** 容器日志（REST 一次性拉取） */
export interface DockerLogsResult {
  /** 下行数据：日志文本 */
  logs: string;
  /** 下行数据：是否因累计大小上限被截断 */
  truncated?: boolean;
}

/** 编排项目日志聚合 */
export interface DockerComposeLogs {
  /** 下行数据：聚合日志文本（多容器每行带 [容器名] 前缀） */
  logs: string;
  /** 下行数据：是否因累计大小上限被截断 */
  truncated?: boolean;
}

/** 日志流一次性票据（60 秒有效） */
export interface DockerLogStreamTicket {
  ticket: string;
  expires_at: number;
}

/** WS 日志流服务端帧 */
export interface DockerLogFrame {
  /** start 确认配置 / line 单行日志 / error 流错误 / end 流结束 / ping 保活 */
  event: "start" | "line" | "error" | "end" | "ping";
  /** line 为日志行内容；error 为说明 */
  data?: string;
  /** 来源容器名（编排多容器合流时有值） */
  container?: string;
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
