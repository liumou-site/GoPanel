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

/** 一次健康检查结果 */
export interface DockerContainerHealthResult {
  start: string;
  end: string;
  exit_code: number;
  output: string;
}

/** 容器健康检查摘要 */
export interface DockerContainerHealth {
  status: "none" | "starting" | "healthy" | "unhealthy";
  failing_streak: number;
  log: DockerContainerHealthResult[];
}

/** 容器详情 */
export interface DockerContainerDetail {
  /** 下行数据：引擎侧容器 ID（Docker hash / LXC 名称） */
  id: string;
  /** 下行数据：容器所属引擎端点；聚合视图下用于文件 / 自愈接口路由 */
  endpoint?: string;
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
  /** 下行数据：是否因 OOM 被终止 */
  oom_killed: boolean;
  /** 下行数据：引擎记录的退出错误 */
  error?: string;
  /** 下行数据：健康检查摘要（未配置健康检查时为空） */
  health?: DockerContainerHealth;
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
  /** 下行数据：LXC 容器磁盘所在路径 */
  disk_dir?: string;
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
export type { DockerImageDetail } from "./image_detail";
export type {
  DockerNetworkContainer,
  DockerNetworkDetail,
  DockerNetworkSubnet,
  DockerNetworkSubnetStatus,
  DockerVolumeContainer,
  DockerVolumeDetail,
} from "./network_detail";
