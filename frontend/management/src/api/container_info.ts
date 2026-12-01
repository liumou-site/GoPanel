/**
 * 容器引擎概览 API：读取内存缓存快照与显式刷新（自 container.ts 拆分）。
 *
 * container.ts 只保留容器 / 镜像 / 网络 / 卷的日常操作，概览这一组负责
 * 「引擎整体状态」，等待时长与后端采集口径绑得比较紧（见下面两处 timeout
 * 说明），单独成文件便于和采集实现对照维护。container.ts 仍原样转出，
 * 既有 `@/api/container` 导入路径不受影响。
 */
import { request } from "@/api/client";
import type {
  DockerBuildCachePruneResult,
  DockerSystemInfo,
} from "@/types/container/response";

/**
 * 容器引擎概览（只读后端内存缓存）。
 *
 * 后端启动即预热缓存，正常情况下毫秒级返回；这里沿用客户端默认 30s 等待，
 * 只在引擎刚切换/冷启动、后端正等一次基础采集完成时才会真正等到这个上限。
 */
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
    // 刷新是「同步完整采集」：基础查询 30s + 磁盘用量扫描（`docker system df`）
    // 最多 120s，所以不能沿用默认 30s，否则镜像多的机器一点刷新就超时。
    timeout: 150000,
  });
}

/**
 * 清理未使用的 Docker 构建缓存。
 *
 * 只清理未被构建引用的缓存，镜像层 / 容器 / 卷不受影响；引擎需要遍历数据根，
 * 与大体积构建缓存对应，沿用磁盘扫描的宽超时。
 */
export function pruneDockerBuildCache() {
  return request<DockerBuildCachePruneResult>({
    url: "/manager/container/build_cache_prune",
    method: "POST",
    timeout: 150000,
  });
}
