/**
 * 商店应用接口响应类型（应用 / 仓库 / 已安装记录）。
 * 安装参数相关类型见 ./options，安装计划相关类型见 ./response_plan。
 */
import type { ListResult } from "@/types/common";

import type {
  StoreAppAI,
  StoreAppDatabase,
  StoreAppPermissions,
  StoreChannel,
  StoreMount,
  StoreNetworkInfo,
  StoreOption,
  StorePort,
} from "./options";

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
  /** 下行数据：所属仓库标识（唯一 key） */
  repo_key: string;
  /** 所属仓库备注名（仓库已删时回退 repo_key；卡片「商店名/唯一key」标签用） */
  repo_name?: string;
  /** 下行数据：应用唯一标识 */
  ident: string;
  /** 下行数据：应用名 */
  name: string;
  /** 下行数据：版本号（应用描述声明的注册版本，平台版本不可用时兜底） */
  version: string;
  /** 平台实际返回的最新版本 tag（卡片优先展示；无快照时为空，回退 version） */
  latest_version?: string;
  /** 同步时从镜像平台查到的实际镜像 tag（查询失败为空，展示回退 version） */
  image_tag?: string;
  /** 下行数据：分类 */
  category: string;
  /** 下行数据：应用类型（docker=容器编排 / binary=二进制+systemd / package=原生安装包；主类型） */
  type: "docker" | "binary" | "package";
  /** 下行数据：支持的全部部署类型（多类型应用安装时可选择） */
  types?: string[];
  /** 下行数据：图标地址 */
  icon: string;
  /** 下行数据：官网（官方产品站，缺省为空） */
  website: string;
  /** 下行数据：主页地址（项目页 / 文档站） */
  homepage: string;
  /** 下行数据：源码仓库地址 */
  repository: string;
  /** 是否开源应用（on/off；on 时 repository 必填，面板据此自动拉取版本 tag） */
  open_source?: string;
  /** 下行数据：开源协议 */
  license: string;
  /** 下行数据：作者 */
  author: string;
  /** 作者 / 团队主页（可空，卡片上可点击） */
  author_url: string;
  /** 发布者（应用发布主体名称，app.toml 的 [publisher] 声明，未声明为空） */
  publisher: string;
  /** 发布者主页（可空，卡片上可点击） */
  publisher_url: string;
  /** 展示用项目地址（repository → homepage → 仓库源地址，由后端派生） */
  project_url: string;
  /** 是否可拉取平台版本列表（项目地址能识别出 GitHub / Gitee / CNB；离线应用为 false） */
  tags_supported: boolean;
  /** 版本列表的平台标识（github / gitee / cnb；不可拉取时为空串） */
  tags_platform?: string;
  /** 决定镜像 tag 的独立参数键：安装版本 == 镜像标签，这些参数由安装版本覆盖、界面不再单独展示 */
  image_tag_keys?: string[];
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
  /** 应用作者自己声明的自定义网络（不含面板补写的官方默认网络），存在时安装网络步骤只展示这些网络 */
  custom_networks?: StoreNetworkInfo[];
  /** 下行数据：特殊权限声明（host 网络 / 容器能力 / 系统文件挂载，安装时需确认），可选 */
  permissions?: StoreAppPermissions;
  /** 下行数据：数据库关联声明列表（[database] / [[databases]]，存在时安装表单按组关联实例），可选 */
  databases?: StoreAppDatabase[];
  /** 下行数据：AI 平台账户绑定声明（[ai]，存在时安装向导展示账户选择器），可选 */
  ai?: StoreAppAI;
  /** 下行数据：是否已安装 */
  installed: boolean;
  /** 下行数据：是否可升级（已安装且商店版本新于已安装版本） */
  upgradable: boolean;
  /** 下行数据：安装次数（来自统计端；未接统计端或查询失败时为 0） */
  install_count: number;
  /** 下行数据：应用描述是否合法 */
  schema_ok: boolean;
  /** 下行数据：安装计划步骤，可选 */
  install_plan?: string[];
}

export type StoreAppListResult = ListResult<StoreAppItem>;

/** 离线安装包上传校验结果（校验通过即已完成应用登记，前端凭 ID 进入既有安装向导） */
export interface StoreOfflineUploadResult {
  /** 应用记录 ID（安装向导用） */
  id: number;
  /** 应用标识 */
  ident: string;
  /** 应用名 */
  name: string;
  /** 版本 */
  version: string;
  /** 部署类型（docker / binary / package） */
  type: "docker" | "binary" | "package";
  /** 分类 */
  category: string;
  /** 简介 */
  summary: string;
  /** 支持架构（空 = 不限） */
  arch: string[];
  /** docker 应用：镜像归档内的镜像引用 */
  images?: string[];
  /** 主应用包落盘文件名 */
  archive: string;
  /** 校验警告（不阻断安装） */
  warnings: string[];
}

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

/** 应用版本 tag 列表（最新在前；容器取镜像 tag，二进制取源码 Git tag） */
export interface StoreRepoTagsResult {
  /** 项目地址（应用描述的 repository 或兜底换算的仓库主页） */
  repo_url: string;
  /** 平台标识（github / gitee / cnb） */
  platform: string;
  /** 取数来源：git=二进制应用的源码 Git tag / registry=容器应用的镜像仓库实际 tag */
  source: "git" | "registry";
  /** tag 列表（最新在前，按商店设置截断展示数量） */
  tags: StoreRepoTag[];
  /** 取数失败 / 快照过期的原因：列表为空时仍允许手填自定义 tag */
  warning?: string;
  /** 该列表最后一次成功同步的时间（Unix 秒；0/缺省 = 本次实时取数或从未成功） */
  updated_at?: number;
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
  /** 应用描述把镜像 tag 写死（未引用 ${STORE_IMAGE_TAG}），image 已按所选版本改写 */
  tag_overridden?: boolean;
  /** 本次实际生效的镜像标签（改写与未改写都是它决定了拉取的 tag） */
  applied_tag?: string;
}

export type {
  StorePlanDatabase,
  StorePlanMount,
  StorePlanSync,
  StorePlanResult,
  StorePlanBinary,
  StorePlanPackage,
} from "./response_plan";

export type {
  StoreInstalledPort,
  StoreInstalledItem,
  StoreInstalledListResult,
  StoreInstalledDetail,
  StoreInstalledEnv,
  StoreUninstallResult,
  StoreUninstallOptions,
  StoreExportPreview,
  StoreUpgradePreview,
} from "./response_installed";
