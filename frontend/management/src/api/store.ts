/** 应用商店 API（仓库源 / 应用 / 动态参数 / 安装）；类型定义见 @/types/store */

import { request } from "@/api/client";
import type {
  StoreApplyDatabaseInput,
  StoreApplyPortInput,
  StoreEnvVarInput,
  StoreMountInput,
  StoreRepoFormData,
} from "@/types/store/request";
import type {
  StoreAppItem,
  StoreAppListResult,
  StoreChannelImageView,
  StoreApplyResult,
  StoreInstalledDetail,
  StoreInstalledEnv,
  StoreInstalledListResult,
  StoreOverview,
  StorePlanResult,
  StoreRepoListResult,
  StoreRepoTagsResult,
  StoreUninstallOptions,
  StoreUninstallResult,
} from "@/types/store/response";

export function getStoreOverview() {
  return request<StoreOverview>({
    url: "/store/overview",
    method: "GET",
  });
}

export function getStoreRepoList(params: {
  /** 上行参数：仓库名关键字，可选 */
  name?: string;
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  size?: number;
}) {
  return request<StoreRepoListResult>({
    url: "/store/repos",
    method: "GET",
    params,
  });
}

export function addStoreRepo(data: StoreRepoFormData) {
  return request<{ id: number }>({
    url: "/store/repos",
    method: "POST",
    data,
  });
}

export function editStoreRepo(id: number, data: StoreRepoFormData) {
  return request<void>({
    url: `/store/repos/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteStoreRepo(id: number) {
  return request<void>({
    url: `/store/repos/${id}`,
    method: "DELETE",
  });
}

export function syncStoreRepo(id?: number) {
  return request<{ apps: number }>({
    url: "/store/repos/sync",
    method: "POST",
    params: id ? { id } : undefined,
  });
}

export function getStoreApps(params: {
  keyword?: string;
  cate?: string;
  /** 应用类型筛选（docker / binary） */
  type?: string;
  /** 版本类型筛选（stable / beta / dev） */
  channel?: string;
  /** 架构筛选：仅返回支持该架构或未限制架构的应用 */
  arch?: string;
  /** 作者 / 团队名称筛选（精确匹配） */
  author?: string;
  /** 仅返回可升级的应用（已安装且商店版本更新） */
  upgradable?: boolean;
  /** 排序方式：空 = 默认（名称）；installs = 按安装次数（数据来自统计端）；
   *  updated = 按应用最后更新时间倒序（新的在前） */
  sort?: string;
  page?: number;
  size?: number;
}) {
  return request<StoreAppListResult>({
    url: "/store/apps",
    method: "GET",
    params,
  });
}

export function getStoreAppDetail(id: number) {
  return request<StoreAppItem>({
    url: `/store/apps/${id}`,
    method: "GET",
  });
}

/** 渲染所选渠道的完整镜像地址（安装向导第 1 步实时展示，参数未填全时返回带占位结果） */
export function previewStoreChannelImage(
  id: number,
  channel: string,
  values: Record<string, string>,
) {
  return request<StoreChannelImageView>({
    url: `/store/apps/${id}/channel-image`,
    method: "POST",
    data: { channel, values },
  });
}

/** 拉取开源应用的项目版本 tag 列表（GitHub / Gitee / CNB，最新在前） */
export function getStoreAppTags(id: number) {
  return request<StoreRepoTagsResult>({
    url: `/store/apps/${id}/tags`,
    method: "GET",
  });
}

export function planStoreApp(
  id: number,
  values: Record<string, string>,
  channel?: string,
  /** 安装向导第二步手工编辑后的编排文件内容（空 = 按模板渲染） */
  compose?: string,
  /** 上行参数：数据库关联信息（应用声明 [database] / [[databases]] 时按组提交） */
  databases?: StoreApplyDatabaseInput[],
  /** 上行参数：自定义取值的参数键（select 脱离枚举，如自定义版本标签） */
  customOptions?: string[],
  /** 上行参数：自定义环境变量（并入 .env 与编排 environment） */
  extraEnv?: StoreEnvVarInput[],
  /** 上行参数：挂载配置（宿主机路径可改 / 新增，含属主属组；空 = 按应用声明处理） */
  mounts?: StoreMountInput[],
  /** 上行参数：端口与防火墙开放选项（按应用 [[ports]] 声明渲染，逐行选择是否放行） */
  ports?: StoreApplyPortInput[],
  /** 上行参数：用户是否已确认应用声明的特殊权限（存在 [permissions] 声明时必填 true） */
  permissionsConfirmed?: boolean,
  /** 上行参数：部署类型 docker / binary（多类型应用必填；空 = 取应用主类型） */
  type?: string,
) {
  return request<StorePlanResult>({
    url: `/store/apps/${id}/plan`,
    method: "POST",
    data: {
      values,
      channel,
      compose,
      databases,
      custom_options: customOptions,
      extra_env: extraEnv,
      mounts,
      ports,
      permissions_confirmed: permissionsConfirmed,
      type,
    },
  });
}

export function applyStoreApp(
  id: number,
  data: {
    /** 上行参数：安装参数键值 */
    values: Record<string, string>;
    /** 上行参数：是否立即执行安装 */
    execute: boolean;
    /** 上行参数：是否自动启动 */
    auto_start: boolean;
    /** 版本类型（渠道），缺省取应用缺省渠道 */
    channel?: string;
    /** 部署类型 docker / binary（多类型应用必填；空 = 取应用主类型） */
    type?: string;
    /** 安装向导第二步手工编辑后的编排文件内容（空 = 按模板渲染） */
    compose?: string;
    /** 上行参数：数据库关联信息（应用声明 [database] / [[databases]] 时按组提交） */
    databases?: StoreApplyDatabaseInput[];
    /** 上行参数：自定义取值的参数键（select 脱离枚举，如自定义版本标签） */
    custom_options?: string[];
    /** 上行参数：自定义环境变量（并入 .env 与编排 environment） */
    extra_env?: StoreEnvVarInput[];
    /** 上行参数：挂载配置（宿主机路径可改 / 新增，含属主属组；空 = 按应用声明处理） */
    mounts?: StoreMountInput[];
    /** 上行参数：端口与防火墙开放选项（按应用 [[ports]] 声明渲染，逐行选择是否放行） */
    ports?: StoreApplyPortInput[];
    /** 上行参数：用户是否已确认应用声明的特殊权限（存在 [permissions] 声明时必填 true） */
    permissions_confirmed?: boolean;
  },
) {
  return request<StoreApplyResult>({
    url: `/store/apps/${id}/apply`,
    method: "POST",
    data,
  });
}

export function getStoreInstalled(params: {
  page?: number;
  size?: number;
  /** 上行参数：关键字（名称 / 标识模糊匹配），可选 */
  keyword?: string;
}) {
  return request<StoreInstalledListResult>({
    url: "/store/installed",
    method: "GET",
    params,
  });
}

export function powerStoreInstalled(
  id: number,
  /** 上行参数：start=启动（up -d） / stop=停止 / restart=重启 */
  action: "start" | "stop" | "restart",
) {
  return request<{ logs: string }>({
    url: `/store/installed/${id}/power`,
    method: "POST",
    params: { action },
  });
}

/** 应用日志时间范围（docker compose logs --since，参考 1Panel 容器日志 fetch 选项） */
export const STORE_LOG_SINCE_OPTIONS = [
  { value: "all", label: "全部" },
  { value: "24h", label: "最近 24 小时" },
  { value: "4h", label: "最近 4 小时" },
  { value: "1h", label: "最近 1 小时" },
  { value: "10m", label: "最近 10 分钟" },
];

export function getStoreInstalledLogs(
  id: number,
  tail = 200,
  since = "all",
  timestamps = false,
) {
  return request<{ logs: string }>({
    url: `/store/installed/${id}/logs`,
    method: "GET",
    params: { tail, since, timestamps: timestamps ? 1 : 0 },
  });
}

export function getStoreInstalledDetail(id: number) {
  return request<StoreInstalledDetail>({
    url: `/store/installed/${id}`,
    method: "GET",
  });
}

/** 读取已安装应用变量文件（.env；二进制应用同时返回服务与运行状态） */
export function getStoreInstalledEnv(id: number) {
  return request<StoreInstalledEnv>({
    url: `/store/installed/${id}/env`,
    method: "GET",
  });
}

/** 保存已安装应用变量文件（.env；二进制应用服务运行中时自动重启生效） */
export function saveStoreInstalledEnv(id: number, content: string) {
  return request<void>({
    url: `/store/installed/${id}/env`,
    method: "PUT",
    data: { content },
  });
}

export function uninstallStoreApp(
  id: number,
  execute: boolean,
  opts: StoreUninstallOptions = {},
) {
  return request<StoreUninstallResult>({
    url: `/store/installed/${id}/uninstall`,
    method: "POST",
    params: {
      execute: execute ? 1 : 0,
      delete_volumes: opts.deleteVolumes ? 1 : 0,
      delete_images: opts.deleteImages ? 1 : 0,
      remove_dir: opts.removeDir ? 1 : 0,
      cleanup_sites: opts.cleanupSites ? 1 : 0,
      cleanup_upstreams: opts.cleanupUpstreams ? 1 : 0,
      cleanup_nodes: opts.cleanupNodes ? 1 : 0,
    },
  });
}
