/** 容器管理 API（容器/镜像/网络/卷） */

import { request, requestBlobWithHeaders } from "@/api/client";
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
  DockerContainerItem,
  DockerContainerStat,
  DockerContainerSize,
  DockerImageImportResult,
  DockerImageItem,
  DockerImageUpdateCheck,
  DockerNetworkItem,
  DockerSystemInfo,
  DockerTerminalTicket,
  DockerVolumeItem,
} from "@/types/container/response";

export function getDockerInfo() {
  return request<DockerSystemInfo>({
    url: "/manager/container/info",
    method: "GET",
  });
}

/** 显式刷新概览：后端同步采集一次并更新内存缓存 */
export function refreshDockerInfo() {
  return request<DockerSystemInfo>({
    url: "/manager/container/info/refresh",
    method: "POST",
  });
}

/** 导出内容来源：compose=原始编排文件原文，derived=逐容器反推 */
export type DockerExportSource = "compose" | "derived";

/** 导出结果（Blob + 内容来源 + 服务端文件名） */
export interface DockerExportResult {
  /** 下行数据：导出的配置文件二进制内容 */
  blob: Blob;
  /** 下行数据：内容来源 compose=原始编排 / derived=逐容器反推 */
  source: DockerExportSource;
  /** 下行数据：服务端 Content-Disposition 建议的文件名（缺失时为空串） */
  filename: string;
}

/**
 * 从 Content-Disposition 响应头解析文件名。
 *
 * 服务端优先给出 RFC 5987 的 `filename*=UTF-8''<百分号编码>`（中文容器名也可用），
 * 没有时退回 ASCII 的 `filename="..."`；两者都没有返回空串（调用方自行兜底命名）。
 */
function parseFilename(disposition?: string): string {
  if (!disposition) return "";
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
  if (utf8?.[1]) {
    try {
      return decodeURIComponent(utf8[1].trim());
    } catch {
      // 编码非法（非预期响应）时退回 ASCII 名，不抛异常打断导出
    }
  }
  const ascii = /filename="?([^";]+)"?/i.exec(disposition);
  return ascii?.[1]?.trim() ?? "";
}

/**
 * 导出单个容器配置。
 * 容器由 compose 编排创建时返回**完整原始 yml**（含项目内全部服务），
 * 否则返回逐容器反推的 compose；
 * 来源见响应头 X-GoPanel-Export-Source，文件名见 Content-Disposition
 * （下载与预览共用同一次请求结果，避免两次导出内容不一致）。
 */
export async function exportDockerContainer(
  id: string,
): Promise<DockerExportResult> {
  const { blob, headers } = await requestBlobWithHeaders({
    url: "/manager/container/container_export",
    method: "GET",
    params: { id },
  });
  return {
    blob,
    source:
      headers["x-gopanel-export-source"] === "compose" ? "compose" : "derived",
    filename: parseFilename(headers["content-disposition"]),
  };
}

/**
 * 全量导出容器配置为 ZIP。
 */
export function exportAllDockerContainers() {
  return requestBlobWithHeaders({
    url: "/manager/container/container_export_all",
    method: "GET",
    timeout: 180000,
  }).then((res) => res.blob);
}

export function getDockerContainers(params: {
  /** 上行参数：容器名模糊匹配，可选 */
  name?: string;
  /** 上行参数：是否包含停止的容器，可选 */
  all?: number;
  /** 容器状态：running / paused / exited / created / dead */
  status?: string;
}) {
  return request<DockerContainerItem[]>({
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
export function getDockerImageDetail(id: string) {
  return request<DockerImageDetail>({
    url: "/manager/container/image_detail",
    method: "GET",
    params: { id },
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
export function importDockerImage(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return request<DockerImageImportResult>({
    url: "/manager/container/image_import",
    method: "POST",
    data: formData,
    timeout: 600000,
    requestOptions: { joinTime: false },
  });
}

export function removeDockerImage(id: string) {
  return request<void>({
    url: "/manager/container/image_remove",
    method: "POST",
    params: { id },
  });
}

/** 镜像更新检测（id 缺省时检测全部带标签镜像；远端逐镜像查询给足超时） */
export function checkDockerImageUpdates(id?: string) {
  return request<DockerImageUpdateCheck[]>({
    url: "/manager/container/image_update_check",
    method: "GET",
    params: id ? { id } : undefined,
    timeout: 90000,
  });
}

/**
 * 手动拉取镜像（创建后台任务，返回 task_id 供弹窗 / 任务中心轮询）。
 * 按引用拉取，本地有没有都行；配置了镜像站时经其加速，拉完自动改回正式引用。
 */
export function pullDockerImage(image: string, mirror?: string) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_pull",
    method: "POST",
    params: { image, mirror: mirror || undefined },
  });
}

/** 拉取镜像更新（创建后台任务，返回 task_id 供弹窗 / 任务中心轮询） */
export function updateDockerImage(id: string) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_update",
    method: "POST",
    params: { id },
  });
}

export function getDockerNetworks() {
  return request<DockerNetworkItem[]>({
    url: "/manager/container/networks",
    method: "GET",
  });
}

/** 卷列表（含占用空间与引用容器数，后端需调用 system df，超时放宽） */
export function getDockerVolumes() {
  return request<DockerVolumeItem[]>({
    url: "/manager/container/volumes",
    method: "GET",
    timeout: 60000,
  });
}

/** 网络详情（列表点击名称后展开详情抽屉） */
export function getDockerNetworkDetail(id: string) {
  return request<DockerNetworkDetail>({
    url: "/manager/container/network_detail",
    method: "GET",
    params: { id },
  });
}

/** 卷详情（含用量与正在使用该卷的容器，后端需调用 system df，超时放宽） */
export function getDockerVolumeDetail(name: string) {
  return request<DockerVolumeDetail>({
    url: "/manager/container/volume_detail",
    method: "GET",
    params: { name },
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

/** 批量查询容器资源使用率（CPU/内存百分比） */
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
