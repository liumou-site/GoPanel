import type { ConfigPaths, SyncKind } from "./response";

/** 配置同步、DNS / 访问地址设置，以及可在线编辑的配置文件条目与结果。 */

export type { SyncKind } from "./response";

/** 本地配置文件摘要 */
export interface LocalConfigFile {
  /** 下行数据：文件路径 */
  file: string;
  /** 下行数据：服务类型 */
  kind: string;
  /** 下行数据：所在目录 */
  dir: string;
  /** 下行数据：大小（字节） */
  size_bytes: number;
  /** 下行数据：关联站点数 */
  site_count: number;
  /** 下行数据：是否可导入 */
  importable: boolean;
  /** 下行数据：错误信息，可选 */
  error?: string;
}

/** 一次同步的目标（目录 + 服务类型 + 路径来源） */
export interface SyncTarget {
  /** 下行数据：服务类型 */
  kind: string;
  /** 下行数据：配置目录 */
  dir: string;
  /** 下行数据：路径来源 */
  source: string;
  /** 下行数据：是否自动探测 */
  auto: boolean;
  /** 下行数据：目录是否存在 */
  exists: boolean;
  /** 下行数据：站点根目录 */
  html_dir: string;
  /** 下行数据：站点目录来源 */
  html_source: string;
}

/** 扫描结果 */
export interface ConfigSyncScanResult {
  /** 下行数据：扫描目录 */
  dir: string;
  /** 下行数据：服务类型 */
  kind: SyncKind;
  /** 下行数据：同步目标列表 */
  targets: SyncTarget[];
  /** 下行数据：面板生效路径 */
  paths: ConfigPaths;
  /** 下行数据：本地配置文件列表 */
  files: LocalConfigFile[];
  /** 下行数据：扫描的目录 */
  scan_dirs: Record<string, string>;
}

/** 同步结果摘要 */
export interface ConfigSyncResult {
  /** 下行数据：导入站点数 */
  imported_proxies: number;
  /** 下行数据：跳过站点数 */
  skipped_proxies: number;
  /** 下行数据：导入文件数 */
  imported_files: number;
  /** 下行数据：跳过文件数 */
  skipped_files: number;
  /** 下行数据：未变更文件数 */
  unchanged_files: number;
  /** 下行数据：导入的文件列表，可选 */
  files?: string[];
  /** 下行数据：同步目标列表，可选 */
  targets?: string[];
  /** 下行数据：错误列表，可选 */
  errors?: string[];
}

/** 跨域配置（与后端 service.CORSConfig 对应） */
export interface CorsConfig {
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：允许的来源 */
  allow_origins: string[];
  /** 下行数据：允许的方法，可选 */
  allow_methods?: string[];
  /** 下行数据：允许的请求头，可选 */
  allow_headers?: string[];
  /** 下行数据：是否允许携带凭据 */
  allow_credentials: boolean;
  /** 下行数据：暴露的响应头，可选 */
  expose_headers?: string[];
  /** 下行数据：预检缓存时间（秒） */
  max_age: number;
}

/** 生效来源：custom=管理后台覆盖，default=启动配置 */
export type CorsSource = "custom" | "default";

export interface CorsResult {
  /** 下行数据：生效配置 */
  effective: CorsConfig;
  /** 下行数据：默认配置 */
  defaults: CorsConfig;
  /** 下行数据：生效来源 */
  source: CorsSource;
}

/** 自定义 DNS 状态视图（与后端 service/settings StateResponse 对应） */
export interface DnsState {
  /** 已保存的配置 */
  settings: {
    /** 是否启用自定义 DNS */
    enabled: boolean;
    /** DNS 服务器地址列表 */
    servers: string[];
    /** 最近更新时间（Unix 秒） */
    updated_at: number;
  };
  /** 当前 resolv.conf 是否已应用该配置 */
  applied: boolean;
  /** 当前 resolv.conf 中生效的 nameserver */
  current_nameservers: string[];
  /** 目标 resolv.conf 实际路径 */
  path: string;
  /** 环境提示（如 resolv.conf 为 systemd-resolved 管理的符号链接） */
  warnings: string[];
}

/** 自定义 DNS 连通性检测 — 单个服务器结果 */
export interface DnsTestResult {
  /** 被检测的服务器地址 */
  server: string;
  /** 是否连通（成功解析出 A 记录） */
  ok: boolean;
  /** 查询耗时（毫秒） */
  latency_ms: number;
  /** 解析出的 IP 地址列表 */
  answers: string[];
  /** 失败原因 */
  error?: string;
}

/** 自定义 DNS 连通性检测结果 */
export interface DnsTestResponse {
  /** 实际使用的检测域名 */
  domain: string;
  /** 各服务器检测结果（按请求顺序） */
  results: DnsTestResult[];
}

/** 访问地址设置（系统设置 → 访问地址，已安装应用端口跳转的 URL 拼接） */
export interface AccessSettings {
  /** 访问地址：协议 + 主机[:端口]，如 http://192.168.1.10:12395（留空=未配置） */
  address: string;
  /** 最近更新时间（Unix 秒，0=从未保存） */
  updated_at: number;
}

/** 镜像池设置（容器管理 → 镜像加速，面板拉取镜像时经此加速） */
export interface ImageMirrorSettings {
  /** 镜像池：主机[:端口] 列表，按拉取尝试顺序（最多 3 个） */
  mirrors?: string[];
  /** 镜像池是否由用户手动管理（false=使用在线且免登录的自动站点池） */
  custom?: boolean;
  /** 最近更新时间（Unix 秒，0=从未保存） */
  updated_at: number;
}

/** 商店设置（应用商店 → 商店设置，安装默认值、版本展示数量与 Hub tag 取数优先方式） */
export interface StoreSettings {
  /** 安装端口是否默认勾选「创建上游」（与后端节点是两个独立资产） */
  default_create_upstream: boolean;
  /** 安装端口是否默认勾选「创建后端节点」 */
  default_create_backend_node: boolean;
  /** 安装端口是否默认勾选「同步开放防火墙」 */
  default_open_firewall: boolean;
  /** 应用版本列表最多展示的 tag 数（默认 3，最大 10） */
  max_version_tags: number;
  /** Docker Hub 镜像 tag 取数优先方式：mirror_first / direct_first / mirror_only */
  hub_tag_priority: string;
  /** 最近更新时间（Unix 秒，0=从未保存） */
  updated_at: number;
}

/** 代理地址设置（系统设置 → 代理地址，面板对外请求统一走代理） */
export interface ProxySettings {
  /** 是否启用代理（关闭时按直连 / 环境变量行为出站，地址保留） */
  enabled: boolean;
  /** 代理地址：http/https/socks5，可带 user:pass@，缺协议自动补 http:// */
  address: string;
  /** 最近更新时间（Unix 秒，0=从未保存） */
  updated_at: number;
}

/** 代理连通性测试结果 */
export interface ProxyTestResponse {
  /** 是否成功（目标返回 <400 的状态码） */
  success: boolean;
  /** 实测使用的代理地址（调用方未指定时为已保存配置） */
  proxy: string;
  /** 实际请求的目标 URL（空缺省时为后端默认值） */
  target: string;
  /** 目标返回的 HTTP 状态码（请求未发出时为 0） */
  status: number;
  /** 从发起请求到收到响应的总耗时（毫秒） */
  latency_ms: number;
  /** 失败原因（成功为空） */
  error?: string;
}

/** 可在线编辑的配置文件条目 */
export interface ConfigFileInfoItem {
  /** 下行数据：文件绝对路径 */
  path: string;
  /** 下行数据：文件名 */
  name: string;
  /** 下行数据：是否为主配置文件 */
  is_main: boolean;
  /** 下行数据：文件大小（字节） */
  size: number;
  /** 下行数据：修改时间（Unix 秒） */
  updated: number;
  /** 下行数据：所属服务类型 */
  kind: SyncKind;
  /** 下行数据：所在配置目录 */
  dir: string;
  /** 下行数据：目录当前是否存在 */
  exists: boolean;
  /** 下行数据：所属落盘目标键（聚合视图 kind=all 时标识原生 / 某容器） */
  target?: string;
  /** 下行数据：目标展示名（如 OpenResty（容器 xxx）） */
  target_label?: string;
}

/** 配置文件内容 */
export interface ConfigFileContent {
  /** 下行数据：文件绝对路径 */
  path: string;
  /** 下行数据：文件内容 */
  content: string;
  /** 下行数据：是否为主配置文件 */
  is_main: boolean;
  /** 下行数据：修改时间（Unix 秒） */
  updated: number;
  /** 下行数据：所属服务类型 */
  kind: SyncKind;
}

/** 保存配置文件结果 */
export interface ConfigFileSaveResult {
  /** 下行数据：保存的文件路径 */
  path: string;
  /** 下行数据：原文件备份路径（新文件为空） */
  backup: string;
  /** 下行数据：是否执行了语法校验 */
  validated: boolean;
  /** 下行数据：语法校验是否通过 */
  validate_passed: boolean;
  /** 下行数据：校验命令输出（通过时为空） */
  validate_output: string;
  /** 下行数据：是否已触发服务重载 */
  reloaded: boolean;
}

/** 配置文件列表结果 */
export interface ConfigFileListResult {
  /** 下行数据：服务类型 */
  kind: SyncKind;
  /** 下行数据：生效配置目录（聚合模式为空） */
  dir: string;
  /** 下行数据：目录当前是否存在 */
  exists: boolean;
  /** 下行数据：文件列表（主配置置顶） */
  list: ConfigFileInfoItem[];
  /** 下行数据：所属落盘目标键（单目标列表可选返回） */
  target?: string;
}
