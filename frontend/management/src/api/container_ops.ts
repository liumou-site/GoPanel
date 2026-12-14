/** Docker 容器写操作 API（生命周期动作 / 重命名 / 提交为镜像） */

import { request } from "@/api/client";
import type {
  DockerLogQuery,
  DockerLogStreamTicket,
  DockerLogsResult,
} from "@/types/container/logs";

/** 容器生命周期动作：start / stop / restart / pause / unpause / kill / remove */
export function dockerContainerAction(
  id: string,
  action: string,
  options?: { timeout?: number; signal?: string },
) {
  return request<void>({
    url: "/manager/container/container_action",
    method: "POST",
    params: { id, action, ...options },
  });
}

/** 在线更新容器 CPU / 内存 / 重启策略（仅 Docker API 兼容引擎） */
export function updateDockerContainer(data: {
  id: string;
  nano_cpus?: number;
  memory_bytes?: number;
  memory_swap_bytes?: number;
  restart_policy?: string;
}) {
  return request<{ warnings?: string[] }>({
    url: "/manager/container/container_update",
    method: "POST",
    data,
  });
}

/** 容器主动出站隔离结果 */
export interface DockerContainerEgressStatus {
  /** 用户意图是否开启 */
  enabled: boolean;
  /** 当前是否已有生效规则（容器运行时） */
  applied: boolean;
  /** 补充说明（容器停止等） */
  message?: string;
}

/** 开启/关闭容器主动出站隔离（只阻断容器发起的新连接，不影响外部访问映射端口） */
export function setDockerContainerEgress(id: string, enabled: boolean) {
  return request<DockerContainerEgressStatus>({
    url: "/manager/container/container_egress",
    method: "POST",
    data: { id, enabled },
  });
}

/** 重命名容器（新名称重复或非法时后端拒绝） */
export function renameDockerContainer(id: string, name: string) {
  return request<{ name: string }>({
    url: "/manager/container/container_rename",
    method: "POST",
    params: { id, name },
  });
}

/** 提交容器为镜像（后台任务：大容器耗时可达分钟级，返回 task_id 供进度跟踪） */
export function commitDockerContainer(data: {
  id: string;
  repo: string;
  tag?: string;
  author?: string;
  comment?: string;
}) {
  return request<{ task_id: string }>({
    url: "/manager/container/container_commit",
    method: "POST",
    data,
    timeout: 0,
  });
}

/**
 * 批量删除容器（后台任务）：逐条 force 删除，立即返回 task_id。
 * 选中容器较多时同步删除必然超时，改为任务中心执行，前端弹窗 / 任务中心轮询进度。
 */
export function removeDockerContainersBatch(ids: string[]) {
  return request<{ task_id: string }>({
    url: "/manager/container/containers_remove",
    method: "POST",
    data: { ids },
    timeout: 0,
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
