export interface SettingsPayload {
  /** 上行参数：按设置分组组织的键值对（键为分组名） */
  [group: string]: Record<string, { value: unknown } | unknown>;
}

/** 保存自定义路径的请求体（留空表示取消该项自定义） */
export interface ConfigPathSaveParams {
  /** 上行参数：nginx 配置目录 */
  nginx_config: string;
  /** 上行参数：nginx 站点根目录 */
  nginx_html: string;
  /** 上行参数：openresty 配置目录 */
  openresty_config: string;
  /** 上行参数：openresty 站点根目录 */
  openresty_html: string;
  /** 上行参数：caddy 配置目录 */
  caddy_config: string;
  /** 上行参数：caddy 站点根目录 */
  caddy_html: string;
  /** 上行参数：是否自动探测路径，可选 */
  auto_detect?: boolean;
}

/** 保存参数：仅暴露四项可调参数 */
export interface CorsSaveParams {
  /** 上行参数：是否启用跨域 */
  enabled: boolean;
  /** 上行参数：允许的来源列表 */
  allow_origins: string[];
  /** 上行参数：是否允许携带凭据 */
  allow_credentials: boolean;
  /** 上行参数：预检缓存时间（秒） */
  max_age: number;
}

/** 自定义 DNS 保存参数（系统设置 → 自定义 DNS） */
export interface DnsSaveParams {
  /** 是否启用自定义 DNS */
  enabled: boolean;
  /** DNS 服务器地址列表（仅 IPv4） */
  servers: string[];
}

/** 自定义 DNS 连通性检测参数 */
export interface DnsTestParams {
  /** 待检测的 DNS 服务器地址列表（仅 IPv4）；留空表示使用系统默认 DNS 检测 */
  servers: string[];
  /** 检测解析的目标域名，留空使用默认域名 */
  domain?: string;
}

/** 新建 / 修改 API Key 参数（修改时 whitelist 传 null 表示不修改） */
export interface ApiKeySaveParams {
  /** 上行参数：展示名 */
  name: string;
  /** 上行参数：备注 */
  remark?: string;
  /** 上行参数：IP 白名单（IP 或 CIDR 列表，必填且不允许「任意地址」） */
  whitelist: string[] | null;
  /** 上行参数：是否启用（可选，仅修改时生效） */
  enabled?: boolean;
}

/** 保存登录背景配置参数（系统设置 → 登录背景） */
export interface LoginBgSaveParams {
  /** 上行参数：是否启用自定义登录背景 */
  enabled: boolean;
  /** 上行参数：背景来源 url=外链 / upload=本地上传（切到 upload 需先上传图片） */
  source: "url" | "upload";
  /** 上行参数：外链地址（source=url 时必填，仅 http/https 或站内绝对路径） */
  url: string;
  /** 上行参数：表单区域遮罩浓度（0-100） */
  mask: number;
}

/** 保存访问地址参数（系统设置 → 访问地址，留空表示清除） */
export interface SaveAccessParams {
  /** 访问地址：协议可缺省，如 http://192.168.1.10:12395 或 https://panel.example.com */
  address: string;
}

/** 保存镜像池参数（系统设置 → 镜像站） */
export interface SaveImageMirrorParams {
  /** 镜像池：可带协议与结尾斜杠（服务端会去掉），最多 3 个；空数组表示清空（拉取直连） */
  mirrors?: string[];
  /** 恢复在线且免登录的自动站点池（true 时忽略 mirrors） */
  auto?: boolean;
}

/** 保存商店设置参数（应用商店 → 商店设置） */
export interface SaveStoreSettingsParams {
  default_create_upstream: boolean;
  default_create_backend_node: boolean;
  default_open_firewall: boolean;
  /** 版本列表展示数量：服务端收敛到 1-10（非正数回退默认 3） */
  max_version_tags: number;
  /** Docker Hub 镜像 tag 取数优先方式：mirror_first / direct_first / mirror_only */
  hub_tag_priority: string;
}

/** 保存代理地址参数（系统设置 → 代理地址；关闭时保留原地址，便于再次启用） */
export interface SaveProxyParams {
  /** 是否启用代理 */
  enabled: boolean;
  /** 代理地址（启用时必填）：http/https/socks5，缺协议自动补 http:// */
  address: string;
}

/** 代理连通性测试参数（系统设置 → 代理地址 → 测试连接） */
export interface ProxyTestParams {
  /** 待测代理地址（留空测已保存且启用的配置） */
  address?: string;
  /** 测试目标 URL（留空用后端默认） */
  target?: string;
}
