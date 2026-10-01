import type { ListResult } from "../../common";

export interface UpstreamItem {
  /** 下行数据：上游组ID */
  id: number;
  /** 下行数据：上游组名 */
  name: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 下行数据：默认权重 */
  weight: number;
  /** 下行数据：最大失败次数 */
  max_fails: number;
  /** 下行数据：失败超时时间（秒） */
  fail_timeout: number;
  /** 下行数据：健康检查开关 */
  health_check: string;
  /** 下行数据：健康检查路径 */
  health_path: string;
  /** 下行数据：启用状态 */
  status: string;
  /** 下行数据：在线状态 */
  online: string;
  /** 下行数据：最近一次检测时间（Unix 秒） */
  last_check_at: number;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段 */
  extra_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 节点数（列表接口带出，节点是唯一事实来源） */
  node_count?: number;
  /** 节点 dial 汇总（host:port，空格分隔） */
  dial?: string;
}

export type UpstreamListResult = ListResult<UpstreamItem>;

/** 上游后端节点（负载均衡多节点） */
export interface UpstreamNodeItem {
  /** 下行数据：节点ID，可选 */
  id?: number;
  /** 下行数据：所属上游组ID，可选 */
  upstream_id?: number;
  /** 下行数据：节点名，可选 */
  name?: string;
  /** 下行数据：节点地址 */
  address: string;
  /** 下行数据：节点端口 */
  port: number;
  /** 下行数据：权重，可选 */
  weight?: number;
  /** 下行数据：最大失败次数，可选 */
  max_fails?: number;
  /** 下行数据：失败超时时间（秒），可选 */
  fail_timeout?: number;
  /** 下行数据：是否备用节点，可选 */
  backup?: string;
  /** 下行数据：启用状态，可选 */
  status?: string;
  /** 下行数据：在线状态，可选 */
  online?: string;
  /** 下行数据：最近一次检测时间（Unix 秒），可选 */
  last_check_at?: number;
}

export interface ProxyItem {
  /** 下行数据：站点ID */
  id: number;
  /** 下行数据：站点名 */
  name: string;
  /** 网站类型：reverse/static/sub_site/tcp_udp */
  type: string;
  /** 下行数据：监听端口 */
  listen_port: number;
  /** 下行数据：域名 */
  domain: string;
  /** 下行数据：路径 */
  path: string;
  /** 下行数据：协议 */
  protocol: string;
  /** 下行数据：负载均衡策略 */
  load_balance: string;
  /** 下行数据：是否启用 SSL */
  ssl_enabled: string;
  /** 引用的托管证书 ID（0 表示不引用，走 Caddy 内置自签） */
  ssl_cert_id?: number;
  /** 引用证书名称（后端回填，只读） */
  ssl_cert_name?: string;
  /** 下行数据：启用状态 */
  status: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段 */
  extra_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
  /** 下行数据：更新时间（Unix 秒） */
  updated: number;
  /** 下行数据：绑定上游组数，可选 */
  upstream_count?: number;
  /** 绑定的上游节点 dial 汇总（host:port，空格分隔） */
  dial?: string;
  /** 静态网站：站点根目录 */
  site_dir?: string;
  /** 静态网站：默认文档（逗号分隔） */
  index_files?: string;
  /** TCP/UDP 代理：协议 tcp/udp */
  proxy_protocol?: string;
  /** TCP/UDP 代理：转发目标 host:port */
  proxy_target?: string;
  /** 子网站：父站点 ID */
  parent_id?: number;
  /** 下行数据：最近一次落盘的配置文件（宿主机路径，空=未落盘） */
  conf_file?: string;
  /** 下行数据：落盘目标键（如 nginx@native / openresty@docker:openresty） */
  deploy_target?: string;
}

export type ProxyListResult = ListResult<ProxyItem>;

export interface ProxyDetailResult {
  /** 下行数据：站点详情 */
  proxy: ProxyItem;
  /** 下行数据：绑定的上游列表 */
  upstreams: Array<{
    /** 上游组ID */
    id: number;
    /** 上游组名 */
    name: string;
    /** 协议 */
    protocol: string;
    /** 在线状态 */
    online: string;
    /** 权重 */
    weight: number;
    /** 是否备用节点 */
    backup: string;
    /** 绑定关系ID */
    bind_id: number;
    /** 节点 dial 汇总（host:port，空格分隔） */
    dial: string;
  }>;
}

/** 单个网站服务（nginx / openresty / caddy）的安装运行状态 */
export interface ProxyServiceItem {
  /** 下行数据：是否已安装 */
  installed: boolean;
  /** 下行数据：是否运行中 */
  running: boolean;
}

/** 网站服务状态 + 默认服务结果 */
export interface ProxyServerStatusResult {
  /** 下行数据：各服务状态 */
  services: {
    /** nginx 服务状态 */
    nginx: ProxyServiceItem;
    /** openresty 服务状态 */
    openresty: ProxyServiceItem;
    /** caddy 服务状态 */
    caddy: ProxyServiceItem;
  };
  /** 当前默认服务：nginx / openresty / caddy / 空（未设置且需用户选择） */
  default: string;
  /** 默认服务是否由自动检测设置（仅一个服务运行） */
  auto: boolean;
}

/** 网站配置预览/导出结果 */
export interface ProxyConfigPreview {
  /** 下行数据：配置文本 */
  content: string;
  /** 下行数据：配置类型 */
  type: string;
  /** 下行数据：建议文件名 */
  filename: string;
}

/** 站点配置可落盘的目标服务（宿主机 / 容器两种形态分别一条） */
export interface WebServerTarget {
  /** 下行数据：服务类型 nginx / openresty / caddy */
  kind: string;
  /** 下行数据：展示名 */
  display_name: string;
  /** 下行数据：运行形态 native / docker */
  run_mode: string;
  /** 下行数据：systemd unit（native） */
  unit: string;
  /** 下行数据：容器名（docker） */
  container: string;
  /** 下行数据：容器 ID（docker） */
  container_id: string;
  /** 下行数据：容器内配置目录（docker；native 同 conf_dir） */
  logical_dir: string;
  /** 下行数据：宿主机视角的站点配置目录（写入目标） */
  conf_dir: string;
  /** 下行数据：服务已安装 */
  installed: boolean;
  /** 下行数据：服务运行中 */
  running: boolean;
  /** 下行数据：配置目录可写 */
  writable: boolean;
  /** 下行数据：服务版本 */
  version: string;
  /** 下行数据：探测提示（如主配置缺 include） */
  warning: string;
  /** 目标唯一键（kind@run_mode[:container]） */
  key: string;
}

/** 单个站点落盘结果 */
export interface ProxyApplyResult {
  /** 下行数据：站点 ID */
  proxy_id: number;
  /** 下行数据：目标键 */
  target: string;
  /** 下行数据：服务类型 */
  kind: string;
  /** 下行数据：运行形态 */
  run_mode: string;
  /** 下行数据：落盘文件（宿主机路径） */
  conf_file: string;
  /** 下行数据：是否已重载服务 */
  reloaded: boolean;
  /** 下行数据：伴随提示 */
  warning: string;
}

/** 全量落盘结果 */
export interface ProxyApplyAllResult {
  /** 下行数据：目标键 */
  target: string;
  /** 下行数据：写入目录 */
  conf_dir: string;
  /** 下行数据：本次写出的站点数 */
  applied: number;
  /** 下行数据：内容一致未重写的站点数 */
  unchanged: number;
  /** 下行数据：失败的站点数 */
  failed: number;
  /** 下行数据：是否已重载服务 */
  reloaded: boolean;
  /** 下行数据：失败明细 */
  errors: string[];
  /** 下行数据：逐站点结果 */
  results: ProxyApplyResult[];
}

export interface IpWhitelistItem {
  /** 下行数据：记录ID */
  id: number;
  /** 下行数据：IP 地址 */
  ip: string;
  /** 下行数据：备注，可选 */
  remark?: string;
  /** 下行数据：高级配置片段 */
  extra_config?: string;
  /** 下行数据：授权访问开关（on/off） */
  auth_enabled?: string;
  /** 下行数据：授权访问认证提示语 */
  auth_realm?: string;
  /** 下行数据：授权用户名列表（不含密码） */
  auth_user_names?: string[];
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

export type IpWhitelistListResult = ListResult<IpWhitelistItem>;

export interface IpBlacklistItem {
  /** 下行数据：IP 地址 */
  ip: string;
  /** 下行数据：连续失败次数 */
  failures: number;
  /** 下行数据：锁定截止时间（Unix 秒） */
  lockedUntil: number;
  /** 下行数据：剩余锁定秒数 */
  remaining: number;
}

export interface IpBlacklistResult {
  /** 下行数据：黑名单列表 */
  list: IpBlacklistItem[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：黑名单功能是否启用 */
  enabled: boolean;
  /** 下行数据：黑名单配置 */
  config: {
    /** 最大失败次数 */
    maxFailures: number;
    /** 锁定时长（秒） */
    lockSeconds: number;
  };
}

export interface SafeEntryInfo {
  /** 下行数据：是否启用安全入口 */
  enabled: boolean;
  /** 下行数据：安全入口路径 */
  path: string;
  /** 下行数据：登录页地址 */
  loginUrl: string;
  /** 下行数据：更新时间（Unix 秒） */
  updatedAt: number;
}
