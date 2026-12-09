/** 网络 / 卷 / 基础设施清理的类型（从 response.ts 拆出以满足行数门禁） */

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
  /** 下行数据：引擎类型（聚合网络/卷候选时返回） */
  engine?: string;
  /** 下行数据：端点所属宿主用户 */
  owner?: string;
  /** 下行数据：所属引擎端点，提交清理时需回传 */
  endpoint?: string;
}

export interface DockerInfraCleanListResult {
  items: DockerInfraCleanItem[];
  degraded?: DegradedTarget[];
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
  /** 下行数据：引擎类型（docker/kiri/podman/nerdctl） */
  engine?: string;
  /** 下行数据：端点所属宿主用户 */
  owner?: string;
  /** 下行数据：所属引擎端点，写操作按它路由 */
  endpoint?: string;
}

/** 多引擎聚合列表的公共形状 */
export interface DegradedTarget {
  endpoint: string;
  kind: string;
  owner?: string;
  reason: string;
}

export interface DockerNetworkListResult {
  items: DockerNetworkItem[];
  degraded?: DegradedTarget[];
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
  /** 下行数据：引擎类型（docker/kiri/podman/nerdctl） */
  engine?: string;
  /** 下行数据：端点所属宿主用户 */
  owner?: string;
  /** 下行数据：所属引擎端点，写操作按它路由 */
  endpoint?: string;
}

export interface DockerVolumeListResult {
  items: DockerVolumeItem[];
  degraded?: DegradedTarget[];
}
