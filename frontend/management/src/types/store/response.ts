/**
 * 商店应用接口响应类型（应用 / 仓库 / 安装计划 / 已安装记录）。
 * 安装参数相关类型见 ./options。
 */
import type { ListResult } from "@/types/common";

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
  /** 下行数据：应用类型（docker=容器编排 / binary=二进制 + systemd 管理；主类型） */
  type: "docker" | "binary";
  /** 下行数据：支持的全部部署类型（多类型应用含 docker 与 binary 两种，安装时可选择） */
  types?: string[];
  /** 下行数据：图标地址 */
  icon: string;
  /** 下行数据：主页地址 */
  homepage: string;
  /** 下行数据：源码仓库地址 */
  repository: string;
  /** 是否开源应用（on/off；on 时 repository 必填，面板据此自动拉取版本 tag） */
  open_source?: string;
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

/** 安装时从容器补齐的宿主机路径（配置初始化：宿主机原本不存在才复制） */
export interface StorePlanSync {
  /** 应用声明的宿主机挂载点（原样展示） */
  host: string;
  /** 宿主机实际目标路径 */
  dir: string;
  /** 容器内源路径（应用声明的 [volumes.sync].from） */
  source: string;
  /** 同步失败是否中断安装 */
  required: boolean;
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
  /** 安装时会从容器补齐的宿主机路径（配置初始化，[volumes.sync] 声明且宿主机缺失） */
  syncs?: StorePlanSync[];
  /** 返回的编排文件是否为用户手工编辑内容 */
  edited: boolean;
  /** 应用声明的特殊权限（[permissions] 段存在且需确认时返回） */
  permissions?: StoreAppPermissions;
  /** 二进制应用的安装计划（应用类型 binary 时返回；compose 恒为空） */
  binary?: StorePlanBinary;
}

/** 二进制应用的安装计划（type = binary 时返回） */
export interface StorePlanBinary {
  /** 下载地址（.tar.gz 归档） */
  url: string;
  /** 解压后可执行文件的相对路径 */
  binary_path: string;
  /** 是否软链接到 /usr/local/bin */
  symlink: boolean;
  /** systemd 单元配置（[Unit] / [Service] 段） */
  unit: string;
  /** 单元落盘绝对路径（/etc/systemd/system 下） */
  unit_file: string;
  /** 解压与应用工作目录（绝对路径） */
  work_dir: string;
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

/** 开源仓库的一个版本 tag */
export interface StoreRepoTag {
  /** tag 名（如 v1.2.3） */
  name: string;
  /** 指向的提交（平台未提供时为空） */
  sha?: string;
  /** 提交时间（RFC3339，平台未提供时为空） */
  date?: string;
}

/** 开源项目版本 tag 列表（最新在前） */
export interface StoreRepoTagsResult {
  /** 项目地址（应用描述的 repository） */
  repo_url: string;
  /** 平台标识（github / gitee / cnb） */
  platform: string;
  /** tag 列表（最新在前，上限 50 条） */
  tags: StoreRepoTag[];
}

export interface StoreChannelImageView {
  /** 命中渠道名（stable / beta / dev） */
  channel: string;
  /** 渠道展示名（稳定版 / 测试版 / 开发版） */
  channel_name: string;
  /** 渲染完成的完整镜像地址（含 registry / 仓库 / tag） */
  image: string;
  /** 渠道声明的镜像模板（含 ${VAR} 占位，未渲染） */
  template: string;
  /** 模板引用但当前尚无取值的变量名（用户未填写），空表示地址已最终形态 */
  unresolved: string[];
  /** 本次渲染实际采用的变量取值（服务端**收到**的参数，用于核对参数有没有传上去） */
  values: { key: string; value: string }[];
}

export type {
  StoreInstalledPort,
  StoreInstalledItem,
  StoreInstalledListResult,
  StoreInstalledDetail,
  StoreInstalledEnv,
  StoreUninstallResult,
  StoreUninstallOptions,
} from "./response_installed";
