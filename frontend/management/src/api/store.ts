/** 应用商店 API（仓库源 / 应用 / 动态参数 / 安装）；已安装应用相关接口见 @/api/storeInstalled */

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
  StoreOfflineUploadResult,
  StoreOverview,
  StorePlanResult,
  StoreRepoListResult,
  StoreRepoTagsResult,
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

/** 创建仓库同步后台任务（不传 id 同步全部），返回 task_id 供进度弹窗轮询 */
export function syncStoreRepo(id?: number) {
  return request<{ task_id: string }>({
    url: "/store/repos/sync",
    method: "POST",
    params: id ? { id } : undefined,
  });
}

export function getStoreApps(params: {
  keyword?: string;
  cate?: string;
  /** 应用类型筛选（docker / binary / package） */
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

/**
 * 渲染所选渠道的完整镜像地址（安装向导第 1 步实时展示，参数未填全时返回带占位结果）。
 * version 为选定的平台版本 tag：非空时参与 STORE_APP_VERSION 渲染，预览与实际安装一致。
 */
export function previewStoreChannelImage(
  id: number,
  channel: string,
  values: Record<string, string>,
  version?: string,
) {
  return request<StoreChannelImageView>({
    url: `/store/apps/${id}/channel-image`,
    method: "POST",
    data: { channel, values, version: version || undefined },
  });
}

/**
 * 拉取应用版本 tag 列表（最新在前）。
 * force=true 跳过服务端 60 秒缓存重新获取：切换镜像源后手动刷新、
 * 或上一次因瞬时网络异常拿到失败结果时使用。
 * image 非空时按该镜像地址实时取数（镜像源参数变化后必须查新仓库）。
 * installType 指定本次部署类型：多类型应用切到 binary 时要取源码 Git tag
 * （带 v 前缀），不能沿用 Docker 镜像 tag（无 v），否则二进制下载会 404。
 */
export function getStoreAppTags(
  id: number,
  force = false,
  image = "",
  installType = "",
) {
  const params: Record<string, string | number> = {};
  if (force) params.force = 1;
  if (image) params.image = image;
  if (installType) params.type = installType;
  return request<StoreRepoTagsResult>({
    url: `/store/apps/${id}/tags`,
    method: "GET",
    params: Object.keys(params).length > 0 ? params : undefined,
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
  /** 上行参数：部署类型 docker / binary / package（多类型应用必填；空 = 取应用主类型） */
  type?: string,
  /** 上行参数：选定的开源版本 tag（空 = 使用应用描述版本；后端校验 tag 存在性） */
  version?: string,
  /** 上行参数：安装向导选择的容器网络（空 = 引擎默认网络） */
  network?: string,
) {
  return request<StorePlanResult>({
    url: `/store/apps/${id}/plan`,
    method: "POST",
    data: {
      values,
      channel,
      version,
      compose,
      databases,
      custom_options: customOptions,
      extra_env: extraEnv,
      mounts,
      ports,
      permissions_confirmed: permissionsConfirmed,
      type,
      network,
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
    /** 选定的开源版本 tag（空 = 使用应用描述版本；后端校验 tag 存在性） */
    version?: string;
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
    /** 上行参数：安装向导选择的容器网络（空 = 引擎默认网络） */
    network?: string;
  },
) {
  return request<StoreApplyResult>({
    url: `/store/apps/${id}/apply`,
    method: "POST",
    data,
  });
}

/** 上传单文件离线安装组合包（应用商店导出的 -offline.tar.gz，内含专用配置与
 * 主应用包），校验通过即完成应用登记；标识冲突时以警告放行（覆盖安装）。
 * 大文件上传需长超时，关闭默认 15s。 */
export function uploadStoreOfflinePackage(file: File) {
  const fd = new FormData();
  fd.append("package", file);
  return request<StoreOfflineUploadResult>({
    url: "/store/offline/upload",
    method: "POST",
    data: fd,
    timeout: 0,
  });
}

/** 列出已导入的离线应用（含安装状态，供重复安装 / 覆盖式升级） */
export function getStoreOfflineApps() {
  return request<StoreAppItem[]>({
    url: "/store/offline/apps",
    method: "GET",
  });
}

/** 删除离线导入的应用（应用记录 + 归档目录；已安装的应用须先卸载） */
export function deleteStoreOfflineApp(id: number) {
  return request<void>({
    url: `/store/offline/apps/${id}`,
    method: "DELETE",
  });
}
