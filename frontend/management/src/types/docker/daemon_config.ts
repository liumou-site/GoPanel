/**
 * Docker 守护进程配置（daemon.json）与生效状态类型。
 *
 * 从 compose_daemon.ts 拆出：配置项与「配置是否已生效」是配置页的两条主线，
 * 与编排 / 终端票据无关，独立成文件后改其一不会碰到其二。
 */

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
  /** 下行数据：是否在 daemon 层启用 IPv6（默认关闭） */
  ipv6: boolean;
  /** 下行数据：是否给新建网络默认启用 IPv6（缺省跟随 ipv6） */
  "enable-ipv6": boolean;
  /** 下行数据：是否用 ip6tables 下发 IPv6 的 NAT / 隔离规则 */
  ip6tables: boolean;
  /** 下行数据：显式指定的 IPv6 地址池，可选 */
  "fixed-cidr-v6"?: string;
  /** 下行数据：是否开启试验特性（IPv6 相关特性需要它） */
  experimental: boolean;
  /** 下行数据：单容器日志上限，可选 */
  "log-max-size"?: string;
  /** 下行数据：日志文件个数，可选 */
  "log-max-file"?: number;
  /** 下行数据：数据根目录，可选 */
  "data-root"?: string;
  /** 下行数据：存储驱动，可选 */
  "storage-driver"?: string;
  /** 下行数据：默认 bridge 网络的 IPv4 地址池，可选 */
  "default-address-pool"?: string;
  /** 下行数据：地址池切分的子网前缀长度，可选 */
  "default-address-pool-size"?: number;
  /** 下行数据：默认 bridge 网络地址（与地址池二选一），可选 */
  bip?: string;
  /** 下行数据：最大并行下载数，可选 */
  "max-concurrent-downloads"?: number;
  /** 下行数据：最大并行上传数，可选 */
  "max-concurrent-uploads"?: number;
  /** 下行数据：容器默认 ulimit（键为 nofile / nproc 等），可选 */
  "default-ulimits"?: Record<string, string>;
}

/**
 * 单个配置项的生效状态：配置值与实际生效值成对给出。
 *
 * 只给「已生效 / 未生效」看不出差别 —— 用户要知道的是「我写的是 10m，
 * 实际跑的是 100m」这种具体差异，因此 configured / runtime 两个值缺一不可。
 */
export interface DockerDaemonItemStatus {
  /** 配置项标识（与 daemon.json 字段同名） */
  key: string;
  /** 配置项中文名（后端下发，前端不再维护第二份对照表） */
  label: string;
  /** 生效状态：active 已生效 / pending_restart 待重启 / unknown 未知 */
  status: "active" | "pending_restart" | "unknown";
  /** 配置文件里的值（未配置时为「（未配置）」） */
  configured?: string;
  /** 引擎实际生效的值 */
  runtime?: string;
  /** 一句话说明 */
  note?: string;
  /** 当前引擎版本下该项是否可用（版本未知时后端一律给 true，不误报） */
  applicable: boolean;
  /** 当前引擎版本下该项是否已废弃（仍可用但不建议） */
  deprecated?: boolean;
  /** 版本边界说明（该项有版本门槛时非空） */
  version_note?: string;
  /** 引入该项所需的最低版本文本（无门槛时为空） */
  min_version?: string;
  /**
   * 是否为常用项（后端下发）。
   *
   * 为 false 的项收进「高级配置」——「哪些算常用」由后端一处定义，
   * 前端不自己再列一份，否则两边迟早对不上。
   */
  basic: boolean;
}

/** 一个可选的存储驱动（后端按数据目录所在文件系统收窄后的候选） */
export interface DockerStorageDriverOption {
  /** 驱动名（写入 daemon.json 的原文） */
  name: string;
  /** 界面展示名 */
  label: string;
  /** 当前文件系统下的推荐项 */
  recommended: boolean;
  /** 一句话说明 */
  note?: string;
}

/**
 * 存储驱动能力：数据目录在哪、因此能用哪些驱动。
 *
 * `detected` 为 false 时后端没能识别文件系统，候选为空 —— 界面此时**不列
 * 候选也不拦**，只提示「未识别」，让用户自己填。猜一个文件系统出来比留白更糟。
 */
export interface DockerStorageCapability {
  /** 数据目录所在文件系统类型（未识别为空） */
  filesystem?: string;
  /** 数据目录实际所在的挂载点（未识别为空） */
  mount_point?: string;
  /** 当前文件系统支持的驱动（按推荐度排序） */
  supported: DockerStorageDriverOption[];
  /** 是否识别到了文件系统 */
  detected: boolean;
  /** 探测结论说明 */
  note?: string;
}

/** Docker 守护进程配置的实际生效状态（引擎 /info 上报） */
export interface DockerDaemonStatus {
  /** 运行时状态是否可读（引擎可达才为 true） */
  available: boolean;
  /** 运行时是否开启 live-restore */
  live_restore: boolean;
  /** 运行时实际使用的 cgroup 驱动 */
  cgroup_driver: string;
  /** 运行时实际使用的防火墙后端 */
  firewall_backend?: string;
  /** 运行时实际使用的存储驱动 */
  storage_driver?: string;
  /** 运行时默认 bridge 网络的网关地址 */
  bip?: string;
  /** 运行时实际生效的默认地址池 */
  default_address_pools?: string[];
  /** 运行时实际生效的镜像加速地址 */
  registry_mirrors?: string[];
  /** 运行时默认日志驱动 */
  log_driver?: string;
  /** 运行时默认日志配置 */
  log_opts?: Record<string, string>;
  /** 运行时是否启用 IPv6 */
  ipv6: boolean;
  /** 运行时是否开启试验特性 */
  experimental: boolean;
  /** 引擎实际使用的数据根目录 */
  data_root?: string;
  /** 引擎版本原始串（读不到为空） */
  engine_version?: string;
  /** 引擎版本是否达到面板最低要求（版本未知时为 true，不误报） */
  version_supported: boolean;
  /** 版本相关说明（版本过低 / 未知时的解释） */
  version_note?: string;
  /** 各配置项逐项状态 */
  items: DockerDaemonItemStatus[];
  /** 存储驱动能力（数据目录文件系统 + 可用驱动候选） */
  storage_capability: DockerStorageCapability;
  /** 读不到时的汇总说明 */
  note?: string;
}
