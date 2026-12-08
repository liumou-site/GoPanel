/** 已安装应用 API（列表筛选 / 详情 / 日志 / 变量 / 电源 / 卸载 / 导出）；类型定义见 @/types/store */

import { request, requestBlob } from "@/api/client";
import type {
  StoreExportPreview,
  StoreInstalledDetail,
  StoreInstalledEnv,
  StoreInstalledListResult,
  StoreUninstallOptions,
  StoreUninstallResult,
  StoreUpgradePreview,
} from "@/types/store/response";

export function getStoreInstalled(params: {
  page?: number;
  size?: number;
  /** 上行参数：关键字（名称 / 标识 / 简介 / 作者 / 分类模糊匹配），可选 */
  keyword?: string;
  /** 上行参数：分类（来自应用描述，精确匹配），可选 */
  cate?: string;
  /** 上行参数：安装类型（docker / binary / package），可选 */
  type?: string;
  /** 上行参数：作者 / 团队名（精确匹配），可选 */
  author?: string;
  /** 上行参数：运行状态（running / stopped / failed / missing / unknown），可选 */
  run_state?: string;
  /** 上行参数：仅返回可升级的应用，可选 */
  upgradable?: boolean;
  /** 上行参数：排序方式（name / installed / upgraded；空 = 安装时间倒序） */
  sort?: string;
}) {
  return request<StoreInstalledListResult>({
    url: "/store/installed",
    method: "GET",
    params,
  });
}

/** 创建「检测已安装应用更新」后台任务：只检测安装记录里的应用，不扫描商店仓库。
 * 立即返回 task_id，前端用 TaskProgress 轮询进度与日志，避免应用过多超时。 */
export function checkStoreInstalledUpdates() {
  return request<{ task_id: string }>({
    url: "/store/installed-updates/check",
    method: "POST",
  });
}

/** 更换已安装应用绑定的 AI 平台账户（后端重写 .env 与安装记录） */
export function switchInstalledAIBinding(
  id: number,
  accountUuid: string,
  model?: string,
) {
  return request<{
    account_uuid: string;
    account_name: string;
    platform_name: string;
    model: string;
    env_keys: string[];
  }>({
    url: `/store/installed/${id}/ai-binding`,
    method: "PUT",
    data: { account_uuid: accountUuid, model: model || "" },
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

/** 一键更新预览：当前实际版本 / 目标 tag / 发布时间 / 发布通道 / 发布说明。
 * 只读接口，发布信息取不到时返回 warning，不阻断更新。 */
export function getStoreUpgradePreview(id: number) {
  return request<StoreUpgradePreview>({
    url: `/store/installed/${id}/upgrade/preview`,
    method: "GET",
  });
}

/** 一键更新到目标版本：保留安装时的自定义参数（选项 / .env / 挂载 /
 * 端口 / 数据库关联 / AI 绑定），只替换主程序。
 * version 仅二进制应用传预览返回的 target_tag；Docker 应用按镜像摘要更新，
 * 不传 tag，后端沿用安装记录中的镜像引用。返回后台任务 ID。 */
export function upgradeStoreInstalled(id: number, version?: string) {
  return request<{ task_id: string }>({
    url: `/store/installed/${id}/upgrade`,
    method: "POST",
    params: version ? { version } : undefined,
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
      cleanup_databases: opts.cleanupDatabases ? 1 : 0,
    },
  });
}

/** 导出预览：核对可导出性，返回架构限定与组合包规范文件名 */
export function getStoreExportPreview(id: number) {
  return request<StoreExportPreview>({
    url: `/store/installed/${id}/export/preview`,
    method: "GET",
  });
}

/** 下载导出的单文件离线安装组合包（内含专用配置与主应用包，大文件需长超时，
 * 关闭默认 15s；docker 应用打包镜像可能耗时数分钟） */
export function downloadStoreExportPackage(id: number) {
  return requestBlob({
    url: `/store/installed/${id}/export/package`,
    method: "GET",
    timeout: 0,
  });
}
