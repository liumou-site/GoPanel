/**
 * 编排 / 终端票据 / Docker 守护进程相关响应类型
 *
 * 从 response.ts 拆出（单文件 ≤ 300 行门禁，ISSUE #41）；response.ts 仍原样
 * 转出这些类型，既有 import 路径不受影响。
 */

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
}

/** 导入镜像（上传 docker save 导出的 tar/tar.gz 归档）结果 */
export interface DockerImageImportResult {
  /** 本次载入的镜像引用（如 nginx:latest） */
  loaded: string[];
  /** Docker 引擎原始输出 */
  output: string;
}

/** 单个配置项的生效状态 */
export interface DockerDaemonItemStatus {
  /** 配置项标识（与 daemon.json 字段同名） */
  key: string;
  /** 生效状态：active 已生效 / pending_restart 待重启 / unknown 未知 */
  status: "active" | "pending_restart" | "unknown";
  /** 配置文件里的值 */
  configured?: string;
  /** 引擎实际生效的值 */
  runtime?: string;
  /** 一句话说明 */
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
  /** 运行时是否启用 IPv6 */
  ipv6: boolean;
  /** 运行时是否开启试验特性 */
  experimental: boolean;
  /** 引擎实际使用的数据根目录 */
  data_root?: string;
  /** 各配置项逐项状态 */
  items: DockerDaemonItemStatus[];
  /** 读不到时的汇总说明 */
  note?: string;
}
