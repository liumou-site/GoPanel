/** Docker 容器 / 镜像详情（列表点击名称后展开的详情抽屉） */

/** 容器挂载项（命名卷 / 绑定挂载 / tmpfs 统一视图） */
export interface DockerContainerMount {
  /** 下行数据：挂载类型（bind/volume/tmpfs） */
  type: string;
  /** 下行数据：卷名（命名卷时有值） */
  name: string;
  /** 下行数据：宿主侧来源（绑定路径或卷在宿主上的位置） */
  source: string;
  /** 下行数据：容器内目标路径 */
  destination: string;
  /** 下行数据：挂载选项（如 ro,z） */
  mode: string;
  /** 下行数据：是否可写 */
  rw: boolean;
}

/** 容器端口映射项 */
export interface DockerContainerPort {
  /** 下行数据：宿主绑定地址（未指定时为空） */
  ip: string;
  /** 下行数据：容器端口 */
  private_port: number;
  /** 下行数据：宿主端口（未发布时为 0） */
  public_port: number;
  /** 下行数据：协议（tcp/udp/sctp） */
  type: string;
}

/** 容器加入的网络端点 */
export interface DockerContainerNetwork {
  /** 下行数据：网络名 */
  name: string;
  /** 下行数据：网络 ID */
  network_id: string;
  /** 下行数据：容器在该网络的 IPv4 地址 */
  ip_address: string;
  /** 下行数据：网关地址 */
  gateway: string;
  /** 下行数据：MAC 地址 */
  mac_address: string;
  /** 下行数据：IPv4 掩码长度 */
  ip_prefix_len: number;
  /** 下行数据：网络别名 */
  aliases: string[];
}

/** 容器 CPU / 内存规格（LXC 适配层写入；其他引擎可能为 0） */
export interface DockerContainerResourceSpec {
  /** 下行数据：绑定的逻辑核数量，0 表示不限 */
  cpu_cores: number;
  /** 下行数据：内存上限（字节），0 表示不限 */
  memory_bytes: number;
  /** 下行数据：swap 上限（字节），0 表示不限 */
  memory_swap_bytes: number;
}

/** 容器详情 */
export interface DockerContainerDetail {
  /** 下行数据：引擎侧容器 ID（Docker hash / LXC 名称） */
  id: string;
  /** 下行数据：面板数字 ID（LXC 从 100 自增，重命名不变） */
  container_id?: number;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：使用的镜像 */
  image: string;
  /** 下行数据：镜像 ID */
  image_id: string;
  /** 下行数据：容器状态（running/exited 等） */
  state: string;
  /** 下行数据：是否运行中 */
  running: boolean;
  /** 下行数据：重启次数 */
  restart_count: number;
  /** 下行数据：退出码 */
  exit_code: number;
  /** 下行数据：创建时间（RFC3339） */
  created: string;
  /** 下行数据：启动时间（RFC3339，未启动为空） */
  started_at: string;
  /** 下行数据：结束时间（RFC3339，运行中为空） */
  finished_at: string;
  /** 下行数据：平台（如 linux/amd64） */
  platform: string;
  /** 下行数据：容器主机名 */
  hostname: string;
  /** 下行数据：工作目录 */
  working_dir: string;
  /** 下行数据：运行用户 */
  user: string;
  /** 下行数据：是否特权模式 */
  privileged: boolean;
  /** 下行数据：重启策略 */
  restart_policy: string;
  /** 下行数据：LXC 宿主机启动时是否自动拉起 */
  onboot: boolean;
  /** 下行数据：LXC 启动顺序，0 表示未设置 */
  start_order: number;
  /** 下行数据：网络模式 */
  network_mode: string;
  /** 下行数据：入口点（空格拼接） */
  entrypoint: string;
  /** 下行数据：启动命令（空格拼接） */
  cmd: string;
  /** 下行数据：环境变量（KEY=VALUE） */
  env: string[];
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：端口映射 */
  ports: DockerContainerPort[];
  /** 下行数据：挂载 */
  mounts: DockerContainerMount[];
  /** 下行数据：加入的网络 */
  networks: DockerContainerNetwork[];
  /** 下行数据：CPU / 内存规格 */
  resources: DockerContainerResourceSpec;
}

/** 镜像详情 */
export interface DockerImageDetail {
  /** 下行数据：镜像 ID */
  id: string;
  /** 下行数据：标签列表 */
  tags: string[];
  /** 下行数据：摘要列表 */
  digests: string[];
  /** 下行数据：镜像总大小（含各层，字节） */
  size_bytes: number;
  /** 下行数据：构建时间（RFC3339） */
  created: string;
  /** 下行数据：架构 */
  architecture: string;
  /** 下行数据：架构变体（如 v8） */
  variant: string;
  /** 下行数据：操作系统 */
  os: string;
  /** 下行数据：系统版本（Windows 有值） */
  os_version: string;
  /** 下行数据：作者 */
  author: string;
  /** 下行数据：镜像注释 */
  comment: string;
  /** 下行数据：最近打标签时间（RFC3339） */
  last_tag_time: string;
  /** 下行数据：入口点（空格拼接） */
  entrypoint: string;
  /** 下行数据：启动命令（空格拼接） */
  cmd: string;
  /** 下行数据：工作目录 */
  working_dir: string;
  /** 下行数据：默认运行用户 */
  user: string;
  /** 下行数据：环境变量（KEY=VALUE） */
  env: string[];
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：暴露端口（如 80/tcp） */
  exposed_ports: string[];
  /** 下行数据：声明的卷路径 */
  volumes: string[];
}

/** 网络 IPAM 子网配置 */
export interface DockerNetworkSubnet {
  /** 下行数据：子网（CIDR） */
  subnet: string;
  /** 下行数据：可分配地址范围（CIDR，未设置时为空） */
  ip_range: string;
  /** 下行数据：网关地址（未设置时为空） */
  gateway: string;
}

/** 网络上的容器端点 */
export interface DockerNetworkContainer {
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：容器 ID */
  id: string;
  /** 下行数据：端点 ID */
  endpoint_id: string;
  /** 下行数据：IPv4 地址（CIDR，未分配时为空） */
  ipv4_address: string;
  /** 下行数据：IPv6 地址（CIDR，未分配时为空） */
  ipv6_address: string;
  /** 下行数据：MAC 地址 */
  mac_address: string;
}

/** 子网的地址分配运行时状态 */
export interface DockerNetworkSubnetStatus {
  /** 下行数据：子网（CIDR） */
  subnet: string;
  /** 下行数据：已占用地址数 */
  ips_in_use: number;
  /** 下行数据：剩余可动态分配地址数 */
  dynamic_ips_available: number;
}

/** 网络详情 */
export interface DockerNetworkDetail {
  /** 下行数据：网络 ID */
  id: string;
  /** 下行数据：网络名 */
  name: string;
  /** 下行数据：网络驱动（bridge/overlay 等） */
  driver: string;
  /** 下行数据：作用域（local/swarm） */
  scope: string;
  /** 下行数据：创建时间（RFC3339） */
  created: string;
  /** 下行数据：是否启用 IPv4 */
  ipv4: boolean;
  /** 下行数据：是否启用 IPv6 */
  ipv6: boolean;
  /** 下行数据：是否仅允许内部互联 */
  internal: boolean;
  /** 下行数据：是否允许手动 attach（swarm） */
  attachable: boolean;
  /** 下行数据：是否为 swarm 路由网格入口网络 */
  ingress: boolean;
  /** 下行数据：是否为「仅配置」网络 */
  config_only: boolean;
  /** 下行数据：配置来源网络（仅配置网络有值） */
  config_from: string;
  /** 下行数据：IPAM 驱动 */
  ipam_driver: string;
  /** 下行数据：子网配置 */
  subnets: DockerNetworkSubnet[];
  /** 下行数据：IPAM 驱动选项（KEY=VALUE） */
  ipam_options: string[];
  /** 下行数据：网络驱动选项（KEY=VALUE） */
  options: string[];
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：已连接的容器 */
  containers: DockerNetworkContainer[];
  /** 下行数据：子网地址分配状态 */
  subnet_stats: DockerNetworkSubnetStatus[];
  /** 下行数据：所属引擎类型 */
  engine?: string;
  /** 下行数据：端点所属宿主用户 */
  owner?: string;
  /** 下行数据：所属引擎端点 */
  endpoint?: string;
}

/** 正在使用某个卷的容器 */
export interface DockerVolumeContainer {
  /** 下行数据：容器 ID */
  id: string;
  /** 下行数据：容器名 */
  name: string;
  /** 下行数据：容器状态（running/exited 等） */
  state: string;
  /** 下行数据：卷在容器内的挂载路径 */
  destination: string;
  /** 下行数据：是否只读挂载 */
  read_only: boolean;
}

/** 卷详情 */
export interface DockerVolumeDetail {
  /** 下行数据：卷名 */
  name: string;
  /** 下行数据：卷驱动 */
  driver: string;
  /** 下行数据：作用域（local/global） */
  scope: string;
  /** 下行数据：宿主机挂载点 */
  mountpoint: string;
  /** 下行数据：创建时间（RFC3339，未提供时为空） */
  created_at: string;
  /** 下行数据：标签（KEY=VALUE） */
  labels: string[];
  /** 下行数据：驱动选项（KEY=VALUE） */
  options: string[];
  /** 下行数据：驱动回报的底层状态（KEY=VALUE） */
  status: string[];
  /** 下行数据：正在使用该卷的容器 */
  containers: DockerVolumeContainer[];
  /** 下行数据：引用容器数（未统计时为 -1） */
  ref_count: number;
  /** 下行数据：占用空间（字节，未统计时为 -1） */
  size: number;
  /** 下行数据：所属引擎类型 */
  engine?: string;
  /** 下行数据：端点所属宿主用户 */
  owner?: string;
  /** 下行数据：所属引擎端点 */
  endpoint?: string;
}
