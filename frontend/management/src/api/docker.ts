/** Docker 管理 API（容器/镜像/网络/卷） */

import { request, requestBlobWithHeaders } from "@/api/client";
import type {
  DockerContainerDetail,
  DockerImageDetail,
  DockerNetworkDetail,
  DockerVolumeDetail,
} from "@/types/docker/detail";
import type {
  DockerLogQuery,
  DockerLogStreamTicket,
  DockerLogsResult,
} from "@/types/docker/logs";
import type {
  DockerContainerItem,
  DockerContainerStat,
  DockerContainerSize,
  DockerDaemonConfig,
  DockerDaemonRestartResult,
  DockerImageImportResult,
  DockerImageItem,
  DockerImageUpdateCheck,
  DockerNetworkItem,
  DockerSystemInfo,
  DockerTerminalTicket,
  DockerVolumeItem,
} from "@/types/docker/response";

export function getDockerInfo() {
  return request<DockerSystemInfo>({
    url: "/manager/docker/info",
    method: "GET",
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
    url: "/manager/docker/container_export",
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
    url: "/manager/docker/container_export_all",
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
    url: "/manager/docker/containers",
    method: "GET",
    params,
  });
}

/** 容器详情（列表点击名称后展开详情抽屉） */
export function getDockerContainerDetail(id: string) {
  return request<DockerContainerDetail>({
    url: "/manager/docker/container_detail",
    method: "GET",
    params: { id },
  });
}

/** 镜像详情（列表点击标签后展开详情抽屉） */
export function getDockerImageDetail(id: string) {
  return request<DockerImageDetail>({
    url: "/manager/docker/image_detail",
    method: "GET",
    params: { id },
  });
}

export function dockerContainerAction(id: string, action: string) {
  return request<void>({
    url: "/manager/docker/container_action",
    method: "POST",
    params: { id, action },
  });
}

/** 容器日志（一次性拉取；实时追踪用 openDockerLogStream） */
export function getDockerContainerLogs(id: string, opts: DockerLogQuery = {}) {
  return request<DockerLogsResult>({
    url: "/manager/docker/container_logs",
    method: "GET",
    params: { id, ...opts },
  });
}

/** 签发容器 / 编排日志流一次性票据（60 秒有效，WS 内可随时切换查询配置） */
export function createDockerLogTicket() {
  return request<DockerLogStreamTicket>({
    url: "/manager/docker/logs_ticket",
    method: "POST",
  });
}

export function getDockerImages(params: {
  name?: string;
  /** 悬空筛选：true=仅悬空镜像（未打标签）/ false=仅已打标签，缺省为全部 */
  dangling?: string;
}) {
  return request<DockerImageItem[]>({
    url: "/manager/docker/images",
    method: "GET",
    params,
  });
}

export function importDockerImage(file: File) {
  const formData = new FormData();
  formData.append("file", file);
  return request<DockerImageImportResult>({
    url: "/manager/docker/image_import",
    method: "POST",
    data: formData,
    timeout: 600000,
    requestOptions: { joinTime: false },
  });
}

export function removeDockerImage(id: string) {
  return request<void>({
    url: "/manager/docker/image_remove",
    method: "POST",
    params: { id },
  });
}

/** 镜像更新检测（id 缺省时检测全部带标签镜像；远端逐镜像查询给足超时） */
export function checkDockerImageUpdates(id?: string) {
  return request<DockerImageUpdateCheck[]>({
    url: "/manager/docker/image_update_check",
    method: "GET",
    params: id ? { id } : undefined,
    timeout: 90000,
  });
}

/** 拉取镜像更新（创建后台任务，返回 task_id 供弹窗 / 任务中心轮询） */
export function updateDockerImage(id: string) {
  return request<{ task_id: string }>({
    url: "/manager/docker/image_update",
    method: "POST",
    params: { id },
  });
}

export function getDockerNetworks() {
  return request<DockerNetworkItem[]>({
    url: "/manager/docker/networks",
    method: "GET",
  });
}

export function getDockerVolumes() {
  return request<DockerVolumeItem[]>({
    url: "/manager/docker/volumes",
    method: "GET",
  });
}

/** 网络详情（列表点击名称后展开详情抽屉） */
export function getDockerNetworkDetail(id: string) {
  return request<DockerNetworkDetail>({
    url: "/manager/docker/network_detail",
    method: "GET",
    params: { id },
  });
}

/** 卷详情（列表点击名称后展开详情抽屉） */
export function getDockerVolumeDetail(name: string) {
  return request<DockerVolumeDetail>({
    url: "/manager/docker/volume_detail",
    method: "GET",
    params: { name },
  });
}

/** 读取 Docker 守护进程配置 */
export function getDockerDaemonConfig() {
  return request<DockerDaemonConfig>({
    url: "/manager/docker/daemon_config",
    method: "GET",
  });
}

/** 更新 Docker 守护进程配置（需重启 Docker 生效） */
export function updateDockerDaemonConfig(cfg: DockerDaemonConfig) {
  return request<void>({
    url: "/manager/docker/daemon_config",
    method: "PUT",
    data: cfg,
  });
}

/** 重启 Docker 守护进程（confirm 必须为「确认重启」，后端逐字校验） */
export function restartDockerDaemon(confirm: string) {
  return request<DockerDaemonRestartResult>({
    url: "/manager/docker/daemon_restart",
    method: "POST",
    data: { confirm },
  });
}

/** 批量查询容器资源使用率（CPU/内存百分比） */
export function getDockerContainerStats(ids: string[]) {
  return request<DockerContainerStat[]>({
    url: "/manager/docker/container_stats",
    method: "GET",
    params: { id: ids.join(",") },
  });
}

/** 容器磁盘占用（按需查询，守护进程侧统计较慢，勿高频调用） */
export function getDockerContainerSize(id: string) {
  return request<DockerContainerSize>({
    url: "/manager/docker/container_size",
    method: "GET",
    params: { id },
  });
}

/** 签发容器终端一次性票据 */
export function createDockerTerminalTicket(container: string) {
  return request<DockerTerminalTicket>({
    url: "/manager/docker/terminal_ticket",
    method: "POST",
    data: { container },
  });
}

/** 重命名容器（新名称重复或非法时后端拒绝） */
export function renameDockerContainer(id: string, name: string) {
  return request<{ name: string }>({
    url: "/manager/docker/container_rename",
    method: "POST",
    params: { id, name },
  });
}

/** 提交容器为镜像（等效 docker commit，大容器耗时较长） */
export function commitDockerContainer(data: {
  id: string;
  repo: string;
  tag?: string;
  author?: string;
  comment?: string;
}) {
  return request<{ image_id: string }>({
    url: "/manager/docker/container_commit",
    method: "POST",
    data,
    timeout: 320000,
  });
}
