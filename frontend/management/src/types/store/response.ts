/**
 * 商店应用接口响应类型（应用 / 仓库 / 安装计划 / 已安装记录）。
 * 安装参数相关类型见 ./options。
 */
import type { ListResult } from "../common";

import type {
  StoreAppDatabase,
  StoreAppPermissions,
  StoreChannel,
  StoreMount,
  StoreOption,
  StorePort,
} from "./options";

/** 安装计划中的数据库关联概要（不回传密码，密码在 vars/.env 中） */
export interface StorePlanDatabase {
  /** 数据库实例 UUID */
  instance_uuid: string;
  /** 实例名称 */
  instance_name: string;
  /** 实例类型（mysql / mariadb） */
  type: string;
  /** 实例来源（local = 本机容器 / remote = 远程） */
  from: string;
  /** 注入 DB_HOST 的连接地址 */
  host: string;
  /** 注入 DB_PORT 的端口 */
  port: number;
  /** 将创建的数据库名 */
  name: string;
  /** 将创建的数据库用户名 */
  username: string;
}

export interface StoreRepoItem {
  /** 下行数据：仓库ID */
  id: number;
  /** 下行数据：唯一 KEY（应用登记与安装目录使用） */
  key: string;
  /** 下行数据：仓库备注名 */
  name: string;
  /** 下行数据：仓库地址 */
  url: string;
  /** 下行数据：分支名 */
  branch: string;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：是否启用 */
  enabled: string;
  /** 下行数据：是否官方仓库 */
  official: string;
  /** 下行数据：优先级 */
  priority: number;
  /** 最近同步到的应用数量 */
  app_count: number;
  /** 下行数据：最近同步时间（Unix 秒） */
  last_sync_at: number;
  /** 下行数据：最近同步错误 */
  last_sync_error: string;
}

export type StoreRepoListResult = ListResult<StoreRepoItem>;

export interface StoreAppItem {
  /** 下行数据：应用ID */
  id: number;
  /** 下行数据：所属仓库标识 */
  repo_key: string;
  /** 下行数据：应用唯一标识 */
  ident: string;
  /** 下行数据：应用名 */
  name: string;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：分类 */
  category: string;
  /** 下行数据：图标地址 */
  icon: string;
  /** 下行数据：主页地址 */
  homepage: string;
  /** 下行数据：源码仓库地址 */
  repository: string;
  /** 下行数据：开源协议 */
  license: string;
  /** 下行数据：作者 */
  author: string;
  /** 作者 / 团队主页（app.toml 的 author_url，可空） */
  author_url: string;
  /** 展示用项目地址（repository → homepage → 仓库源地址，由后端派生） */
  project_url: string;
  /** 展示用作者 / 团队名称（取 app.toml 的 author） */
  project_author: string;
  /** 展示用作者 / 团队主页（认不出时为空串，前端据此决定是否可点击） */
  project_author_url: string;
  /** 下行数据：一句话简介 */
  summary: string;
  /** 下行数据：详细描述 */
  description: string;
  /** 下行数据：标签（逗号包围列表） */
  tags: string;
  /** 下行数据：依赖要求 */
  requires: string;
  /** 缺省版本类型（stable / beta / dev） */
  channel: string;
  /** 可用版本类型（逗号包围列表，如 ,stable,beta,） */
  channels: string;
  /** 支持架构（逗号包围列表，如 ,amd64,arm64,；空表示不限） */
  arch: string;
  /** 缺省版本类型展示名 */
  channel_label: string;
  /** 可选版本类型（安装时选择） */
  channel_list?: StoreChannel[];
  /** 支持架构（空表示不限） */
  arch_list?: string[];
  /** 应用最后更新时间（Unix 秒；描述声明优先，其次文件时间/同步时间） */
  updated_at: number;
  /** 下行数据：安装参数定义，可选 */
  options?: StoreOption[];
  /** 下行数据：挂载声明，可选 */
  volumes?: StoreMount[];
  /** 下行数据：端口声明，可选 */
  ports?: StorePort[];
  /** 下行数据：特殊权限声明（host 网络 / 容器能力 / 系统文件挂载，安装时需确认），可选 */
  permissions?: StoreAppPermissions;
  /** 下行数据：数据库关联声明列表（[database] / [[databases]]，存在时安装表单按组关联实例），可选 */
  databases?: StoreAppDatabase[];
  /** 下行数据：是否已安装 */
  installed: boolean;
  /** 下行数据：是否可升级（已安装且商店版本新于已安装版本） */
  upgradable: boolean;
  /** 下行数据：应用描述是否合法 */
  schema_ok: boolean;
  /** 下行数据：安装计划步骤，可选 */
  install_plan?: string[];
}

export type StoreAppListResult = ListResult<StoreAppItem>;

export interface StoreOverview {
  /** 下行数据：仓库数 */
  repos: number;
  /** 下行数据：应用数 */
  apps: number;
  /** 下行数据：已安装数 */
  installed: number;
  /** 下行数据：各分类应用数 */
  categories: Record<string, number>;
  /** 各作者 / 团队的应用数量（前端「按作者筛选」用） */
  authors: Record<string, number>;
  /** 下行数据：最近同步时间（Unix 秒） */
  last_sync: number;
  /** 下行数据：同步错误数 */
  sync_errors: number;
  /** 面板所在主机架构（用于「仅显示支持本机架构」筛选） */
  arch: string;
}

/** 安装前需要准备权限的挂载目录（按声明 uid/gid 调整宿主机目录属主） */
export interface StorePlanMount {
  /** 声明的挂载路径（原样展示） */
  host: string;
  /** 实际处理的宿主机绝对路径 */
  dir: string;
  /** 目标属主：数字 uid 或英文用户名（原样展示） */
  uid: string;
  /** 目标属组：数字 gid 或英文组名（原样展示，空 = 缺省取 uid） */
  gid: string;
}

export interface StorePlanResult {
  /** 下行数据：应用标识 */
  ident: string;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：compose 编排内容 */
  compose: string;
  /** 明文变量文件路径（统一规范：编排文件同目录的 .env） */
  env_file: string;
  /** 统一规范下 .env 的最终明文内容（含已有条目与注释） */
  env_content?: string;
  /** 脱敏模板文件路径（.env.example） */
  example_file?: string;
  /** 本次真正写入 .env 的键（值未变化的不计入） */
  env_written?: string[];
  /** 下行数据：安装参数键值 */
  vars: Record<string, string>;
  /** 下行数据：告警列表 */
  warnings: string[];
  /** 下行数据：数据库关联概要列表（声明了关联且已选实例时返回，按组排列），可选 */
  databases?: StorePlanDatabase[];
  /** 安装前会调整属主的挂载目录 */
  mounts?: StorePlanMount[];
  /** 返回的编排文件是否为用户手工编辑内容 */
  edited: boolean;
  /** 应用声明的特殊权限（[permissions] 段存在且需确认时返回） */
  permissions?: StoreAppPermissions;
}

export interface StoreApplyResult {
  /** 下行数据：后台安装任务 ID（execute=true 时返回；前端轮询 /tasks/{id} 展示进度） */
  task_id?: string;
  /** 下行数据：应用标识 */
  ident: string;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：compose 编排内容 */
  compose: string;
  /** 下行数据：工作目录 */
  work_dir: string;
  /** 明文变量文件路径（统一规范：编排文件同目录的 .env） */
  env_file: string;
  /** 脱敏模板文件路径（.env.example） */
  example: string;
  /** 下行数据：写入的变量键列表 */
  vars: string[];
  /** 下行数据：执行日志 */
  logs: string;
  /** 下行数据：是否已执行安装 */
  executed: boolean;
  /** 编排文件是否被用户在向导中手工编辑 */
  edited: boolean;
  /** 下行数据：应用时间（Unix 秒） */
  applied_at: number;
}

/** 已发布宿主端口（含访问类型） */
export interface StoreInstalledPort {
  /** 宿主端口 */
  port: number;
  /** 访问类型：http/https（Web 端口，可拼接跳转 URL）/ tcp/udp（数据库、DNS 等非 Web 端口，不跳转） */
  type: "http" | "https" | "tcp" | "udp";
}

export interface StoreInstalledItem {
  /** 下行数据：记录ID */
  id: number;
  /** 下行数据：应用标识 */
  ident: string;
  /** 下行数据：应用名 */
  app_name: string;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：所属仓库标识 */
  repo_key: string;
  /** 下行数据：工作目录（相对面板工作目录） */
  work_dir: string;
  /** 下行数据：工作目录绝对路径（由后端换算） */
  work_dir_abs: string;
  /** 下行数据：.env 文件路径 */
  env_file: string;
  /** 下行数据：变量列表（文本） */
  vars: string;
  /** 下行数据：安装状态 */
  status: string;
  /** 下行数据：安装日志 */
  logs: string;
  /** 下行数据：安装人 */
  installed_by: string;
  /** 下行数据：安装时间（Unix 秒） */
  installed_at: number;
  /** 下行数据：应用图标地址（来自应用描述，认不出为空） */
  icon?: string;
  /** 下行数据：分类（来自应用描述） */
  category?: string;
  /** 下行数据：简介（来自应用描述） */
  summary?: string;
  /** 下行数据：商店版本是否新于已安装版本 */
  upgradable?: boolean;
  /** 下行数据：容器运行状态 running / starting / unhealthy / stopped / missing / unknown */
  run_state:
    | "running"
    | "starting"
    | "unhealthy"
    | "stopped"
    | "missing"
    | "unknown"
    | string;
  /** 下行数据：已发布的宿主端口（升序去重，含访问类型） */
  ports?: StoreInstalledPort[]; /** 下行数据：反向代理访问地址（应用端口自动创建的上游被站点绑定时给出，SSL 启用为 https） */
  proxy_urls: string[];
}

export type StoreInstalledListResult = ListResult<StoreInstalledItem>;

/** 安装记录详情（含渲染后的编排文件内容） */
export interface StoreInstalledDetail {
  /** 下行数据：安装记录 */
  record: StoreInstalledItem;
  /** 下行数据：compose 编排内容 */
  compose: string;
  /** 编排文件缺失（工作目录中不存在 compose.yaml） */
  missing: boolean;
  /** 工作目录的绝对路径（record.work_dir 为相对路径，由后端换算） */
  work_dir_abs: string;
  /** 应用描述文件在仓库中的地址（认不出时为空串） */
  repo_raw_url: string;
}
