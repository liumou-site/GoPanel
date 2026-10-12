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
