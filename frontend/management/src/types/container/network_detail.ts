/** 网络 / 卷详情类型（从 detail.ts 拆出，保持 @/types/container/detail 再导出） */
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
