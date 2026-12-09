/** 构建版本信息（对应 config.VersionInfo） */
export interface BuildInfo {
  /** 下行数据：构建版本号，可选 */
  Number?: string;
  /** 下行数据：版本标签，可选 */
  Label?: string;
  /** 下行数据：安装包名，可选 */
  Package?: string;
  /** 下行数据：构建时间，可选 */
  BuildTime?: string;
  /** 下行数据：构建操作系统，可选 */
  BuildOS?: string;
  /** 下行数据：构建架构，可选 */
  BuildArch?: string;
  /** 下行数据：提交ID，可选 */
  CommitID?: string;
}

/** 授权信息（对应 lib.LicenseData，宽松定义） */
export interface LicenseInfo {
  /** 下行数据：授权密钥，可选 */
  Key?: string;
  /** 下行数据：授权详情，可选 */
  Info?: {
    /** 客户名称，可选 */
    Name?: string;
    /** 授权ID，可选 */
    LicenseID?: string;
    /** 授权域名，可选 */
    Domain?: string;
    /** 绑定机器ID，可选 */
    MachineID?: string;
    /** 过期时间，可选 */
    Expiration?: string;
    /** 授权功能列表，可选 */
    Feature?: string[];
  };
}

/** GET /dashboard/summary 的资源统计（对应 dashboard.Summary） */
export interface DashboardSummary {
  /** 反向代理数量 */
  proxies: number;
  /** SSL 证书数量 */
  certificates: number;
  /** 已过期 SSL 证书数量 */
  expired_certificates: number;
  /** 上游组数量 */
  upstreams: number;
  /** 后端节点数量（upstream_node） */
  backend_nodes: number;
  /** 后端节点在线数（online=on） */
  backend_nodes_online: number;
  /** 后端节点离线数（总数 - 在线，off / unknown 计入） */
  backend_nodes_offline: number;
  /** 主机节点数量 */
  host_nodes: number;
  /** 主机节点在线数 */
  host_nodes_online: number;
  /** 主机节点离线数（unknown 计入） */
  host_nodes_offline: number;
  /** 待审批的接入申请数 */
  host_node_applies: number;
  /** 堡垒机主机数量 */
  ssh_hosts: number;
  /** DNS 账号数量 */
  dns_accounts: number;
  /** 连接检测正常的 DNS 账号数（unknown=未检测不计入） */
  dns_accounts_ok: number;
  /** 连接检测失败的 DNS 账号数 */
  dns_accounts_fail: number;
  /** 数据库实例数量 */
  databases: number;
  /** 应用数据库数量（纳管实例内的库记录合计） */
  app_databases: number;
  /** 已安装应用数量 */
  installed_apps: number;
  /** AI 平台（服务商）数量 */
  ai_platforms: number;
  /** AI 平台账户数量 */
  ai_accounts: number;
  /** 连接检测正常的 AI 账户数（health_status=ok） */
  ai_accounts_ok: number;
  /** 连接检测异常的 AI 账户数（health_status=failed） */
  ai_accounts_fail: number;
  /** 纳管的容器引擎数量 */
  container_engines: number;
  /** 采集成功的容器引擎数量 */
  container_engines_up: number;
  /** 是否至少有一个容器引擎可用（全部不可用时容器数值为 0） */
  docker_available: boolean;
  /** 全部引擎容器总数 */
  docker_containers: number;
  /** 全部引擎运行中容器数 */
  docker_running: number;
  /** 全部引擎镜像数量 */
  docker_images: number;
}

/** 体检等级：优秀 / 良好 / 及格 / 不及格 / 未知 */
export type CheckGrade = "excellent" | "good" | "pass" | "fail" | "unknown";

/**
 * 首页体检总分卡片数据（对应 GET /dashboard/check）。
 *
 * score 是「本机 + 全部在线受管节点」的**平均分**，grade 取**最低分节点**的等级
 * （木桶口径）：一台机器开不了机，不该被其余机器的满分抬成「优秀」。
 */
export interface DashboardCheckSummary {
  /** 是否采到至少一台（false 时 score 无意义，卡片显示「—」） */
  available: boolean;
  /** 平均分 0~100 */
  score: number;
  /** 总览等级 */
  grade: CheckGrade;
  /** 最低分节点的分值 */
  min_score: number;
  /** 最低分节点名（单机部署时即本机主机名） */
  min_name: string;
  /** 参与体检的节点数（含本机） */
  nodes: number;
  /** 采集失败的节点数（离线 / 不可达） */
  failed: number;
  /** 所有节点「必须处理」条数合计 */
  error: number;
  /** 所有节点「建议处理」条数合计 */
  warning: number;
  /** 本次体检完成时间（Unix 秒，0=从未体检过）；首页展示的是上一次结果，不是实时值 */
  collected_at: number;
}

/** 首页聚合数据（资源统计 + 版本/授权信息） */
export interface DashboardData {
  /** 下行数据：资源统计 */
  summary: DashboardSummary;
  /** 下行数据：授权信息，可选 */
  license?: LicenseInfo;
  /** 下行数据：是否展示过期时间，可选 */
  showExpirationTime?: number;
  /** 下行数据：构建版本信息，可选 */
  buildInfo?: BuildInfo;
}

/**
 * 导航树节点（对应 navigate.Item，json:",omitempty" -> PascalCase）
 */
export interface NavItem {
  /** 下行数据：是否显示，可选 */
  Display?: boolean;
  /** 下行数据：菜单名 */
  Name: string;
  /** 菜单链接（后端字段为 Action） */
  Action?: string;
  /** 下行数据：图标，可选 */
  Icon?: string;
  /** 下行数据：角标，可选 */
  Badge?: string;
  /** 下行数据：打开方式（新标签等），可选 */
  Target?: string;
  /** 下行数据：是否不受限，可选 */
  Unlimited?: boolean;
  /** 下行数据：权限功能点，可选 */
  Feature?: string;
  /** 下行数据：分组名，可选 */
  Group?: string;
  /** 下行数据：权限标题，可选 */
  PermTitle?: string;
  /** 下行数据：子菜单列表，可选 */
  Children?: NavItem[];
}

/** 已注册路由项（对应 echo.Route，无 json tag，PascalCase；Handler 为 json:"-" 不输出） */
export interface RouteInfo {
  /** 下行数据：绑定主机，可选 */
  Host?: string;
  /** 下行数据：HTTP 方法 */
  Method: string;
  /** 下行数据：路由路径 */
  Path: string;
  /** 下行数据：路由名，可选 */
  Name?: string;
  /** 下行数据：响应格式，可选 */
  Format?: string;
  /** 下行数据：路径参数名列表，可选 */
  Params?: string[];
  /** 下行数据：路由前缀，可选 */
  Prefix?: string;
  /** 下行数据：路由元数据，可选 */
  Meta?: Record<string, unknown>;
}
