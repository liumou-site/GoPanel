/**
 * 服务管理类型定义
 *
 * 对应后端 internal/service/servicemgr 的数据结构：
 * systemd 状态、生命周期、容器挂载映射与配置/站点数据。
 */

/** 执行环境信息 */
export interface ServiceEnvironment {
  /** 是否检测到可用的 systemctl */
  systemd: boolean;
  /** 部署/权限提示 */
  hint: string;
}

/** 服务运行方式 */
export type ServiceRunMode = "native" | "docker";

/** 容器挂载项 */
export interface ServiceMount {
  /** bind / volume / tmpfs */
  type: string;
  /** 宿主机源路径 */
  source: string;
  /** 容器内挂载点 */
  destination: string;
  /** 是否可写 */
  rw: boolean;
}

/** 服务容器信息 */
export interface ServiceContainer {
  id: string;
  name: string;
  image: string;
  state: string;
  status: string;
  /** 是否 host 网络模式 */
  host_network: boolean;
  /** 容器重启策略（always / unless-stopped / on-failure / no） */
  restart_policy: string;
  mounts: ServiceMount[];
}

/** 服务匹配到的容器候选（多实例选择用） */
export interface ServiceContainerCandidate {
  /** 容器 ID */
  id: string;
  /** 容器名 */
  name: string;
  /** 镜像名 */
  image: string;
  /** running / exited 等 */
  state: string;
  /** 人类可读状态描述 */
  status: string;
  /** 是否 host 网络模式 */
  host_network: boolean;
}

/** 主配置文件探测结果 */
export interface ServiceConfigFile {
  /** 容器/宿主机内逻辑路径 */
  path: string;
  /** 映射后的宿主机路径 */
  host_path: string;
  /** 用途说明 */
  description: string;
  /** 宿主机路径是否可读 */
  available: boolean;
  /** native / bind / volume / docker_api */
  read_via: string;
}

/** 站点配置目录探测结果 */
export interface ServiceConfigDir {
  path: string;
  host_path: string;
  files: string[];
}

/** 解析出的站点数据 */
export interface ServiceSite {
  domains: string[];
  listen: string[];
  roots: string[];
  upstreams: string[];
  source: string;
}

/** 服务配置总览 */
export interface ServiceConfig {
  mode: ServiceRunMode;
  files: ServiceConfigFile[];
  site_dirs: ServiceConfigDir[];
  sites: ServiceSite[];
}

/** 单个服务状态 */
export interface ServiceStatus {
  /** 服务标识（nginx / openresty / caddy） */
  name: string;
  /** 展示名 */
  display_name: string;
  /** 说明 */
  description: string;
  /** 实际使用的 systemd unit（容器模式为容器名） */
  unit: string;
  /** 是否安装 */
  installed: boolean;
  /** 是否运行中 */
  running: boolean;
  /** 是否开机自启 */
  enabled: boolean;
  /** active / inactive / failed / unknown */
  active_state: string;
  /** 版本号（探测失败为空） */
  version: string;
  /** native / docker */
  run_mode: ServiceRunMode;
  /** 容器信息（容器运行时） */
  container?: ServiceContainer;
  /** 配置与站点数据 */
  config?: ServiceConfig;
  /** 当前选中的容器 ID（容器模式；默认 host 网络运行中优先） */
  selected_container: string;
  /** 匹配到的容器候选（多实例时供手动选择） */
  containers: ServiceContainerCandidate[];
}

/** 服务管理总览 */
export interface ServiceSnapshot {
  /** 下行数据：执行环境 */
  environment: ServiceEnvironment;
  /** 下行数据：各服务状态 */
  services: ServiceStatus[];
}

/** 服务生命周期操作 */
export type ServiceAction =
  "start" | "stop" | "restart" | "reload" | "enable" | "disable";

/** 操作响应 */
export interface ServiceActionResult {
  /** 下行数据：服务名 */
  name: string;
  /** 下行数据：执行的操作 */
  action: ServiceAction;
  /** 下行数据：操作后的服务状态 */
  status: ServiceStatus;
}

/** 配置文件内容（按需读取） */
export interface ServiceFileContent {
  path: string;
  host_path: string;
  read_via: string;
  content: string;
  truncated: boolean;
}

/** Fail2ban 单个 jail 的封禁概览 */
export interface Fail2banJail {
  /** 下行数据：jail 名称 */
  name: string;
  /** 下行数据：当前封禁数 */
  currently_banned: number;
  /** 下行数据：累计封禁数 */
  total_banned: number;
  /** 下行数据：当前封禁的 IP 清单 */
  banned_ips: string[];
  /** 下行数据：监控的日志文件 */
  file_list: string[];
}

/** Fail2ban 封禁概览 */
export interface Fail2banOverview {
  /** 下行数据：当前封禁总数 */
  total_banned: number;
  /** 下行数据：各 jail 封禁详情 */
  jails: Fail2banJail[];
}

/** 服务在线安装任务创建结果 */
export interface ServiceInstallResult {
  /** 下行数据：后台任务 ID（弹窗轮询进度） */
  task_id: string;
}
