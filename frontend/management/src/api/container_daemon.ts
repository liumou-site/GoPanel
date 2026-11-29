/**
 * Docker 守护进程（daemon.json）API：配置读写、生效状态、安全重启与服务日志。
 *
 * 从 api/container.ts 拆出：这一组接口围绕「改配置 → 重启生效」这条链路，
 * 与容器/镜像/网络/卷的日常操作不是同一类动作 —— 尤其安全重启，它会
 * 短暂停掉全部容器，值得单独一个文件说清楚。container.ts 仍原样转出，
 * 既有 `@/api/container` 导入路径不受影响。
 */
import { request } from "@/api/client";
import type {
  DockerDaemonConfig,
  DockerDaemonLogs,
  DockerDaemonRestartResult,
  DockerDaemonStatus,
  DockerMirrorSourcesResult,
  DockerMirrorSourcesView,
} from "@/types/container/response";

/** 读取 Docker 守护进程配置 */
export function getDockerDaemonConfig() {
  return request<DockerDaemonConfig>({
    url: "/manager/container/daemon_config",
    method: "GET",
  });
}

/** 读取 Docker 守护进程配置的实际生效状态（daemon.json 与引擎 /info 比对） */
export function getDockerDaemonStatus() {
  return request<DockerDaemonStatus>({
    url: "/manager/container/daemon_status",
    method: "GET",
  });
}

/** 更新 Docker 守护进程配置（需重启 Docker 生效） */
export function updateDockerDaemonConfig(cfg: DockerDaemonConfig) {
  return request<void>({
    url: "/manager/container/daemon_config",
    method: "PUT",
    data: cfg,
  });
}

/**
 * 安全重启 Docker 守护进程（confirm 必须为「确认重启」，后端逐字校验）。
 *
 * 后端在重启前后会做四件事：备份 daemon.json → 预检配置 → 重启并校验 →
 * 失败则还原旧配置再重启。返回结果里带步骤记录、完整报告与最近 200 条
 * 服务日志，前端据此呈现「到底发生了什么」。
 * 超时放宽：等待守护进程恢复最长 60 秒，加上还原重试可能更久。
 */
export function restartDockerDaemon(confirm: string) {
  return request<DockerDaemonRestartResult>({
    url: "/manager/container/daemon_restart",
    method: "POST",
    data: { confirm },
    timeout: 240000,
  });
}

/** 读取 Docker 服务（docker.service）最近 200 条日志 */
export function getDockerDaemonLogs() {
  return request<DockerDaemonLogs>({
    url: "/manager/container/daemon_logs",
    method: "GET",
  });
}

/** 查询镜像加速源与当前两种加速配置（面板加速 / 系统加速） */
export function getDockerMirrorSources() {
  return request<DockerMirrorSourcesView>({
    url: "/manager/container/mirror_sources",
    method: "GET",
  });
}

/** 强制刷新镜像加速源（忽略 KV 缓存，重新请求上游） */
export function refreshDockerMirrorSources() {
  return request<DockerMirrorSourcesResult>({
    url: "/manager/container/mirror_sources_refresh",
    method: "POST",
  });
}

/** 保存面板加速镜像池（完整列表覆盖；auto=true 恢复自动站点池） */
export function saveDockerMirrorPool(mirrors: string[], auto = false) {
  return request<{ mirrors: string[]; custom: boolean }>({
    url: "/manager/container/mirror_pool",
    method: "POST",
    // auto 与 mirrors 互斥，恢复自动站点池时不提交 mirrors
    data: auto ? { auto: true } : { mirrors },
  });
}

/** 保存拉取策略：parallel（并行多站竞速，默认）/ serial（串行兜底） */
export function saveDockerPullStrategy(strategy: string) {
  return request<{ strategy: string }>({
    url: "/manager/container/pull_strategy",
    method: "POST",
    data: { strategy },
  });
}

/**
 * 应用为系统加速：仅更新 daemon.json 的 registry-mirrors 并安全重启 Docker。
 * confirm 必须为「确认重启」（后端逐字校验）；返回安全重启的完整结果。
 */
export function applyDockerMirrorSystem(mirrors: string[], confirm: string) {
  return request<DockerDaemonRestartResult>({
    url: "/manager/container/mirror_system",
    method: "POST",
    data: { mirrors, confirm },
    timeout: 240000,
  });
}
