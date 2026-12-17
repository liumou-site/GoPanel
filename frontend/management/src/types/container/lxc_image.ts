/** 容器管理 — LXC 专属镜像与创建参数类型 */

/** 国内高校 / 教育网预置 LXC 镜像站 */
export interface LXCMirrorPreset {
  label: string;
  url: string;
  note: string;
}

/** LXC 镜像源设置 */
export interface LXCMirrorSettings {
  mirror: string;
  default: string;
  presets: LXCMirrorPreset[];
  updated_at: number;
}

/** 镜像站连通性检测结果 */
export interface LXCMirrorCheckResult {
  reachable: boolean;
  mirror: string;
  latency_ms: number;
  images: number;
  message?: string;
}

/** 一个 LXC 镜像（download 缓存或本地 rootfs 归档） */
export interface LXCImageEntry {
  id: string;
  name: string;
  dist: string;
  release: string;
  arch: string;
  variant: string;
  /** remote=download 模板缓存；local=面板上传或宿主机本地模板文件 */
  source: "remote" | "local";
  /** 本地文件来源目录：面板镜像目录 / PVE 模板缓存 / 自定义镜像目录 */
  storage?: string;
  /** 本地归档文件名（远程缓存为空） */
  file?: string;
  /** 镜像文件的宿主机绝对路径 */
  path?: string;
  build?: string;
  server?: string;
  size: number;
  created: number;
}

/** 拉取 LXC 镜像参数 */
export interface LXCPullImageOptions {
  dist: string;
  release: string;
  arch: string;
  variant?: string;
  mirror?: string;
}

/** 容器网卡参数（对齐 PVE net[n]） */
export interface LXCNetworkOptions {
  /** veth（桥接口）/ macvlan（物理网卡）；空按 veth 处理 */
  link_type?: "veth" | "macvlan";
  /** 宿主接入点：veth 为桥接口，macvlan 为物理网卡；空则自动探测 */
  bridge?: string;
  /** dhcp / static / none */
  mode?: "dhcp" | "static" | "none";
  /** 静态地址，CIDR 形式，如 192.168.1.20/24 */
  ip?: string;
  /** 静态网关 */
  gateway?: string;
  /** 802.1Q VLAN ID，0 表示不打标签 */
  vlan?: number;
  /** 自定义 MAC，空则由 LXC 生成 */
  mac?: string;
  /** 网卡 MTU，0 表示沿用宿主桥 */
  mtu?: number;
}

/** 宿主机目录绑定挂载（类似 docker -v） */
export interface LXCBindMount {
  /** 宿主机目录绝对路径 */
  source: string;
  /** 容器内路径绝对路径 */
  target: string;
  /** 只读挂载 */
  readonly?: boolean;
}

/** 目录绑定调整的只读预览参数；切换读写复用 add，由后端识别为 update */
export interface LXCBindPreviewOptions {
  name: string;
  action: "add" | "remove";
  source: string;
  target?: string;
  readonly?: boolean;
}

/** 目录绑定调整预览结果 */
export interface LXCBindPreviewResult {
  name: string;
  action: "add" | "update" | "remove" | "nochange";
  current?: LXCBindMount;
  desired?: LXCBindMount;
  would_change: boolean;
  would_restart: boolean;
}

/** 从镜像创建 LXC 容器参数 */
export interface LXCCreateContainerOptions {
  name: string;
  image_id: string;
  start: boolean;
  mirror?: string;
  /** 容器主机名，空则取容器名 */
  hostname?: string;
  /** CPU 核数，0 表示不限制 */
  cores?: number;
  /** 内存上限（MiB），0 表示不限制 */
  memory_mb?: number;
  /** swap 上限（MiB），0 表示不限制 */
  swap_mb?: number;
  /** 系统磁盘容量（GiB），ext4 镜像承载 rootfs；0/缺省表示默认 10 GiB */
  rootfs_size_gb?: number;
  /** 宿主机存储根目录；留空使用安装目录下 data/lxc/disk，可按磁盘空间修改 */
  disk_dir?: string;
  /** 宿主机开机时自动启动 */
  onboot?: boolean;
  /** 启动顺序（1-100，数字越小越先启动；onboot 开启时生效） */
  start_order?: number;
  /** 容器内 nameserver */
  nameserver?: string;
  /** 容器内 search 域 */
  search_domain?: string;
  /** 宿主机目录绑定挂载（不复制源目录） */
  binds?: LXCBindMount[];
  network?: LXCNetworkOptions;
}

/** LXC 默认存储配置 */
export interface LXCStorageSettings {
  /** 当前默认容器磁盘保存根目录 */
  dir: string;
}

/** 预检条目 */
export interface LXCPreflightItem {
  key: string;
  level: "error" | "warning" | "info";
  message: string;
  detail?: string;
}

/** 预检计划的最终参数 */
export interface LXCPreflightPlan {
  hostname: string;
  cores: number;
  memory_mb: number;
  swap_mb: number;
  link_type?: "veth" | "macvlan";
  bridge?: string;
  ip?: string;
  image_id: string;
  source: string;
  disk_dir?: string;
}

/** 预检结果 */
export interface LXCPreflightResult {
  ok: boolean;
  items: LXCPreflightItem[];
  host: {
    cpus: number;
    mem_total_mb: number;
    mem_avail_mb: number;
    swap_avail_mb: number;
    disk_free_mb: number;
    disk_dir?: string;
    default_disk_dir?: string;
    bridge?: string;
    /** 当前 GoPanel 进程是否启用了 NoNewPrivileges */
    no_new_privs: boolean;
  };
  plan: LXCPreflightPlan;
}

/** 创建接口返回：后台任务 ID，创建进度与步骤见任务中心 */
export interface LXCCreateTaskStart {
  task_id: string;
}

/** 镜像索引中的一条可拉取项（同步自镜像站 index-system） */
export interface LXCIndexEntry {
  dist: string;
  release: string;
  arch: string;
  variant: string;
  build: string;
  url: string;
  available: boolean;
}

/** 本地索引分页结果 */
export interface LXCIndexPage {
  mirror: string;
  fetched_at: number;
  count: number;
  total: number;
  page: number;
  page_size: number;
  /** 从未同步或超过 24 小时未更新 */
  stale: boolean;
  items: LXCIndexEntry[];
}

/** 索引筛选维度 */
export interface LXCIndexFacets {
  dists: string[];
  arches: string[];
  variants: string[];
}

/** 索引查询响应 */
export interface LXCIndexResponse {
  page: LXCIndexPage;
  facets: LXCIndexFacets;
}

/** 索引查询条件 */
export interface LXCIndexQuery {
  q?: string;
  dist?: string;
  arch?: string;
  variant?: string;
  page?: number;
  page_size?: number;
}

/** 索引同步结果 */
export interface LXCIndexSyncResult {
  mirror: string;
  fetched_at: number;
  count: number;
}
