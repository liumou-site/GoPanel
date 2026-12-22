/** store 已安装应用相关下行类型（自 response.ts 拆分，response.ts 再导出保持导入路径不变）。 */
import type { ListResult } from "@/types/common";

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
  /** 下行数据：安装状态（installed / installed:edited / installing / failed） */
  status: string;
  /** 下行数据：安装中的后台任务 ID（仅 status=installing 且任务仍在运行时返回） */
  install_task_id?: string;
  /** 下行数据：安装日志 */
  logs: string;
  /** 下行数据：安装人 */
  installed_by: string;
  /** 下行数据：安装时间（Unix 秒） */
  installed_at: number;
  /** 下行数据：绑定的 AI 平台账户 UUID（空=未绑定） */
  ai_account_uuid?: string;
  /** 下行数据：安装时使用的 AI 模型 */
  ai_model?: string;
  /** 下行数据：应用图标地址（来自应用描述，认不出为空） */
  icon?: string;
  /** 下行数据：分类（来自应用描述） */
  category?: string;
  /** 下行数据：应用类型（docker / binary，来自应用描述，认不出为空） */
  type?: string;
  /** 下行数据：容器所属引擎（docker / kiri / podman / nerdctl，仅容器引用解析到时返回） */
  engine?: string;
  /** 下行数据：容器引擎所属宿主用户（rootless 引擎） */
  engine_owner?: string;
  /** 下行数据：简介（来自应用描述） */
  summary?: string;
  /** 下行数据：作者 / 团队名（来自应用描述，认不出为空） */
  author?: string;
  /** 下行数据：作者 / 团队主页（来自应用描述） */
  author_url?: string;
  /** 下行数据：发布者（来自应用描述，未声明为空） */
  publisher?: string;
  /** 下行数据：发布者主页（来自应用描述） */
  publisher_url?: string;
  /** 下行数据：应用官网（来自应用描述，未声明为空） */
  website?: string;
  /** 下行数据：应用主页（项目页 / 文档站，来自应用描述，未声明为空） */
  homepage?: string;
  /** 下行数据：源码 / 项目仓库地址（来自应用描述，官网缺失时按钮退到它） */
  repository?: string;
  /** 下行数据：当前实际版本（二进制应用探测 version_arg 得到的运行版本；空=未探测） */
  current_version?: string;
  /** 下行数据：当前版本来源：probe=探测（实际运行版本）/ record=安装记录 */
  current_version_source?: "probe" | "record" | string;
  /** 下行数据：更新判定方式 image=按 Docker 镜像摘要 / tag=按二进制版本 tag */
  update_mode?: "image" | "tag" | string;
  /** 下行数据：有更新的镜像引用（仅 Docker 镜像更新） */
  image_ref?: string;
  /** 下行数据：本地镜像摘要（仅 Docker 镜像更新） */
  current_image_digest?: string;
  /** 下行数据：远端镜像摘要（仅 Docker 镜像更新） */
  target_image_digest?: string;
  /** 下行数据：可升级时的目标 tag（tag 原文，v 前缀以平台为准） */
  target_tag?: string;
  /** 下行数据：平台最新版本 tag 原文，供「已是最新」展示 */
  latest_version?: string;
  /** 下行数据：当前已是平台最新版本 */
  is_latest?: boolean;
  /** 下行数据：目标版本发布通道：stable / prerelease / dev */
  target_channel?: string;
  /** 下行数据：目标版本通道展示名（正式版 / 预发布 / 开发版） */
  target_channel_label?: string;
  /** 下行数据：目标版本是否为平台标记的预发布 */
  target_prerelease?: boolean;
  /** 下行数据：目标版本发布时间（Unix 秒，0=未知） */
  target_published_at?: number;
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

/** 已安装应用变量文件（.env 编辑弹窗展示） */
export interface StoreInstalledEnv {
  /** 安装类型（docker / binary） */
  type: string;
  /** 变量文件绝对路径 */
  env_file: string;
  /** 当前文件内容（KEY=VALUE 行） */
  content: string;
  /** systemd 服务名（binary 应用；docker 为空） */
  service: string;
  /** 服务是否运行中（binary 应用） */
  active: boolean;
  /** 变量模板内容（.env.example，编辑参考） */
  example?: string;
}

/** 卸载动作预览 / 执行结果（关联资源清单仅预览时返回，供卸载对话框展示） */
export interface StoreUninstallResult {
  logs: string;
  /** 直挂应用上游的关联网站名 */
  sites?: string[];
  /** app_ident 匹配的关联上游名 */
  upstreams?: string[];
  /** app_ident 匹配的关联后端节点名 */
  nodes?: string[];
  /** 安装时创建的关联数据库（实例 / 库名，勾选后随卸载一并删除） */
  databases?: { instance_name: string; name: string }[];
}

/** 卸载清理选项（级联依赖方向：网站 → 上游 → 后端节点；数据库独立勾选） */
export interface StoreUninstallOptions {
  deleteVolumes?: boolean;
  deleteImages?: boolean;
  removeDir?: boolean;
  cleanupSites?: boolean;
  cleanupUpstreams?: boolean;
  cleanupNodes?: boolean;
  /** 同步删除安装时创建的关联数据库与专属账号 */
  cleanupDatabases?: boolean;
}

/** 已安装应用导出离线安装包预览（导出对话展示：架构限定 + 两份文件规范文件名） */
export interface StoreExportPreview {
  /** 安装记录 ID */
  id: number;
  /** 应用标识 */
  ident: string;
  /** 应用名 */
  name: string;
  /** 导出版本（实际安装的版本） */
  version: string;
  /** 导出部署类型（docker / binary） */
  type: string;
  /** 导出包限定架构（仅当前宿主机架构） */
  arch: string;
  /** docker 应用：将打包进主应用包的镜像清单 */
  images?: string[];
  /** 是否离线导入的应用（主应用包直接复用原包） */
  offline: boolean;
  /** 单文件离线安装组合包规范文件名 */
  package_name: string;
  /** 包内专用配置文件条目名（app.toml） */
  config_name: string;
  /** 包内主应用包条目名（images.tar.gz / app.tar.gz） */
  archive_name: string;
  /** 阻断导出的问题（非空时下载接口返回 400） */
  problems?: string[];
  /** 不阻断导出的提示 */
  warnings?: string[];
}

/** 一键更新预览：更新前展示目标版本、发布时间、发布通道与发布说明 */
export interface StoreUpgradePreview {
  /** 安装记录 ID */
  id: number;
  /** 应用标识 */
  ident: string;
  /** 部署类型（docker / binary） */
  type: string;
  /** 当前实际版本（二进制应用为探测到的运行版本，探测失败回退安装记录） */
  current_version: string;
  /** 当前版本来源：probe=探测 / record=安装记录 */
  current_version_source: "probe" | "record" | string;
  /** 更新判定方式：image=按 Docker 镜像摘要 / tag=按二进制版本 tag */
  update_mode: "image" | "tag" | string;
  /** 有更新的镜像引用（仅 Docker 镜像更新） */
  image_ref: string;
  /** 本地镜像摘要（仅 Docker 镜像更新） */
  current_image_digest: string;
  /** 远端镜像摘要（仅 Docker 镜像更新） */
  target_image_digest: string;
  /** 目标 tag 原文（如 v0.4.2 / 0.1.18，以平台为准；空=无目标 tag；Docker 镜像更新为空） */
  target_tag: string;
  /** 平台最新版本 tag 原文与「当前已是最新」状态 */
  latest_version: string;
  is_latest: boolean;
  /** 目标版本发布通道：stable / prerelease / dev */
  target_channel: string;
  /** 目标版本通道展示名（正式版 / 预发布 / 开发版） */
  target_channel_label: string;
  /** 目标版本是否为平台标记的预发布 */
  target_prerelease: boolean;
  /** 目标版本发布时间（Unix 秒，0=未知） */
  target_published_at: number;
  /** 该 tag 的发布说明正文（平台未提供时为空） */
  release_notes: string;
  /** 发布页地址（「查看发布页」入口，可能为空） */
  release_url: string;
  /** 是否存在可升级版本 */
  has_update: boolean;
  /** 降级原因（发布信息取不到 / 该版本没有发布说明），不阻断更新 */
  warning?: string;
}
