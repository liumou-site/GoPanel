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

/** 容器详情 */
export interface DockerContainerDetail {
  /** 下行数据：容器 ID */
  id: string;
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
