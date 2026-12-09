/** 容器管理 API（容器/镜像/网络/卷） */

import { request } from "@/api/client";
import type {
  DockerContainerDetail,
  DockerImageDetail,
  DockerNetworkDetail,
  DockerVolumeDetail,
} from "@/types/container/detail";
import type {
  DockerLogQuery,
  DockerLogStreamTicket,
  DockerLogsResult,
} from "@/types/container/logs";
import type {
  DockerContainerListResult,
  DockerContainerStat,
  DockerContainerSize,
  DockerImageImportResult,
  DockerImageItem,
  DockerImageSyncResult,
  DockerImageUpdateCheck,
  DockerNetworkItem,
  DockerNetworkListResult,
  DockerTerminalTicket,
  DockerVolumeItem,
  DockerVolumeListResult,
} from "@/types/container/response";

/** 引擎概览与配置导出分别在 container_info / container_export（本文件原样转出，导入路径不变） */
export {
  getDockerInfo,
  pruneDockerBuildCache,
  refreshDockerInfo,
} from "./container_info";
export {
  exportDockerContainer,
  exportAllDockerContainers,
} from "./container_export";
export type {
  DockerExportResult,
  DockerExportSource,
} from "./container_export";

export function getDockerContainers(params: {
  /** 上行参数：容器名模糊匹配，可选 */
  name?: string;
  /** 上行参数：是否包含停止的容器，可选 */
  all?: number;
  /** 容器状态：running / paused / exited / created / dead */
  status?: string;
  /** 引擎类型筛选：docker / kiri / podman / nerdctl / lxc；留空为全部 */
  engine?: string;
}) {
  return request<DockerContainerListResult>({
    url: "/manager/container/containers",
    method: "GET",
    params,
  });
}

/** 容器详情（列表点击名称后展开详情抽屉） */
export function getDockerContainerDetail(id: string) {
  return request<DockerContainerDetail>({
    url: "/manager/container/container_detail",
    method: "GET",
    params: { id },
  });
}

/** 镜像详情（列表点击标签后展开详情抽屉） */
export function getDockerImageDetail(id: string, endpoint?: string) {
  return request<DockerImageDetail>({
    url: "/manager/container/image_detail",
    method: "GET",
    params: { id, endpoint },
  });
}

/** 容器日志（一次性拉取；实时追踪用 openDockerLogStream） */
export function getDockerContainerLogs(id: string, opts: DockerLogQuery = {}) {
  return request<DockerLogsResult>({
    url: "/manager/container/container_logs",
    method: "GET",
    params: { id, ...opts },
  });
}

/** 签发容器 / 编排日志流一次性票据（60 秒有效，WS 内可随时切换查询配置） */
export function createDockerLogTicket() {
  return request<DockerLogStreamTicket>({
    url: "/manager/container/logs_ticket",
    method: "POST",
  });
}

export function getDockerImages(params: {
  name?: string;
  /** 悬空筛选：true=仅悬空镜像（未打标签）/ false=仅已打标签，缺省为全部 */
  dangling?: string;
  /** 目标引擎端点；留空聚合全部 Docker API 兼容引擎 */
  endpoint?: string;
  /** 引擎类型筛选：docker / kiri / podman / nerdctl；留空为全部 */
  engine?: string;
}) {
  return request<DockerImageItem[]>({
    url: "/manager/container/images",
    method: "GET",
    params,
  });
}

/**
 * 导入镜像归档（创建后台导入任务，返回 task_id）。
 *
 * 上传阶段仍要等（把归档传到服务端落临时文件），但引擎加载已经在后台跑：
 * 进度与日志经任务中心 / 任务日志文件实时可见，不再受前端 15 秒超时限制。
 */
export function importDockerImage(file: File, endpoint?: string) {
  const formData = new FormData();
  formData.append("file", file);
  if (endpoint) {
    formData.append("endpoint", endpoint);
  }
  return request<DockerImageImportResult>({
    url: "/manager/container/image_import",
    method: "POST",
    data: formData,
    timeout: 600000,
    requestOptions: { joinTime: false },
  });
}

export function removeDockerImage(id: string, endpoint?: string) {
  return request<void>({
    url: "/manager/container/image_remove",
    method: "POST",
    params: { id, endpoint },
  });
}

/** 镜像更新检测（id 缺省时检测全部带标签镜像；远端逐镜像查询给足超时） */
export function checkDockerImageUpdates(id?: string, endpoint?: string) {
  return request<DockerImageUpdateCheck[]>({
    url: "/manager/container/image_update_check",
    method: "GET",
    params: id ? { id, endpoint } : endpoint ? { endpoint } : undefined,
    timeout: 90000,
  });
}

/**
 * 手动拉取镜像（创建后台任务，返回 task_id 供弹窗 / 任务中心轮询）。
 * 按引用拉取，本地有没有都行；配置了镜像站时经其加速，拉完自动改回正式引用。
 */
export function pullDockerImage(
  image: string,
  mirror?: string,
  endpoint?: string,
) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_pull",
    method: "POST",
    params: { image, mirror: mirror || undefined, endpoint },
  });
}

/**
 * 同步镜像到其它 Docker 兼容引擎（源端 save → 目标端 load 后台任务）。
 */
export function syncDockerImages(input: {
  images: string[];
  fromEndpoint: string;
  toEndpoint: string;
}): Promise<DockerImageSyncResult> {
  return request<DockerImageSyncResult>({
    url: "/manager/container/image_sync",
    method: "POST",
    data: {
      images: input.images,
      from_endpoint: input.fromEndpoint,
      to_endpoint: input.toEndpoint,
    },
  });
}

/**
 * 导出镜像为 tar（创建后台任务，返回 task_id）。
 * 文件默认保留 24 小时，任务成功后可在任务中心下载。
 */
export function exportDockerImage(image: string, endpoint?: string) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_export",
    method: "POST",
    params: { image, endpoint },
  });
}

/** 拉取镜像更新（创建后台任务，返回 task_id 供弹窗 / 任务中心轮询） */
export function updateDockerImage(id: string, endpoint?: string) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_update",
    method: "POST",
    params: { id, endpoint },
  });
}

/** 网络列表：兼容旧的 endpoint 字符串入参；后端聚合多引擎后返回 items + degraded */
export async function getDockerNetworks(
  query?: string | { endpoint?: string; engine?: string },
): Promise<DockerNetworkItem[]> {
  const params = typeof query === "string" ? { endpoint: query } : query;
  const res = await request<DockerNetworkListResult | DockerNetworkItem[]>({
    url: "/manager/container/networks",
    method: "GET",
    params,
  });
  return Array.isArray(res) ? res : (res.items ?? []);
}

/** 卷列表（含占用空间与引用容器数，后端需调用 system df，超时放宽） */
export async function getDockerVolumes(query?: {
  endpoint?: string;
  engine?: string;
}): Promise<DockerVolumeItem[]> {
  const res = await request<DockerVolumeListResult | DockerVolumeItem[]>({
    url: "/manager/container/volumes",
    method: "GET",
    params: query,
    timeout: 60000,
  });
  return Array.isArray(res) ? res : (res.items ?? []);
}

/** 网络详情（列表点击名称后展开详情抽屉） */
export function getDockerNetworkDetail(id: string, endpoint?: string) {
  return request<DockerNetworkDetail>({
    url: "/manager/container/network_detail",
    method: "GET",
    params: { id, endpoint },
  });
}

/** 卷详情（含用量与正在使用该卷的容器，后端需调用 system df，超时放宽） */
export function getDockerVolumeDetail(name: string, endpoint?: string) {
  return request<DockerVolumeDetail>({
    url: "/manager/container/volume_detail",
    method: "GET",
    params: { name, endpoint },
    timeout: 60000,
  });
}

/** Docker 守护进程配置与安全重启接口在 daemon.ts（本文件仍原样转出，导入路径不变） */
export {
  getDockerDaemonConfig,
  getDockerDaemonStatus,
  updateDockerDaemonConfig,
  restartDockerDaemon,
  getDockerDaemonLogs,
} from "./container_daemon";

/** 批量查询容器资源使用率（CPU/内存百分比 + 累计流量与实时速率） */
export function getDockerContainerStats(ids: string[]) {
  return request<DockerContainerStat[]>({
    url: "/manager/container/container_stats",
    method: "GET",
    params: { id: ids.join(",") },
  });
}

/** 容器磁盘占用（按需查询，守护进程侧统计较慢，勿高频调用） */
export function getDockerContainerSize(id: string) {
  return request<DockerContainerSize>({
    url: "/manager/container/container_size",
    method: "GET",
    params: { id },
  });
}

/** 签发容器终端一次性票据 */
export function createDockerTerminalTicket(container: string) {
  return request<DockerTerminalTicket>({
    url: "/manager/container/terminal_ticket",
    method: "POST",
    data: { container },
  });
}
