/** 容器扩展 API：事件、文件、自愈、LXC 快照、镜像构建与扫描。 */
import { request, requestBlob } from "@/api/client";
import type { ContainerEngineEvent } from "@/types/container/events";
import type { ContainerFileList } from "@/types/container/files";
import type { ContainerHealPolicy } from "@/types/container/heal";
import type {
  ImageBuildOptions,
  ImageScanOptions,
} from "@/types/container/image_ops";
import type { LXCSnapshot } from "@/types/container/lxc_snapshot";

/** 引擎最近事件（最近一小时，按时间倒序） */
export function getContainerEvents(params?: {
  engine?: string;
  endpoint?: string;
  limit?: number;
}) {
  return request<ContainerEngineEvent[]>({
    url: "/manager/container/events",
    method: "GET",
    params,
  });
}

/** 容器内目录列表 */
export function getContainerFiles(id: string, path: string, endpoint?: string) {
  return request<ContainerFileList>({
    url: "/manager/container/container_files",
    method: "GET",
    params: { id, path, endpoint },
  });
}

/** 下载容器内单个文件（返回 Blob，由调用方触发保存） */
export function downloadContainerFile(
  id: string,
  path: string,
  endpoint?: string,
) {
  return requestBlob({
    url: "/manager/container/container_file_download",
    method: "GET",
    params: { id, path, endpoint },
    timeout: 600000,
  });
}

/** 上传文件到容器内目录 */
export function uploadContainerFile(input: {
  id: string;
  path: string;
  file: File;
  endpoint?: string;
}) {
  const form = new FormData();
  form.append("id", input.id);
  form.append("path", input.path);
  if (input.endpoint) form.append("endpoint", input.endpoint);
  form.append("file", input.file);
  return request<void>({
    url: "/manager/container/container_file_upload",
    method: "POST",
    data: form,
    timeout: 600000,
  });
}

/** 读取容器健康自愈策略 */
export function getContainerHealPolicy(id: string, endpoint?: string) {
  return request<ContainerHealPolicy>({
    url: "/manager/container/container_heal_policy",
    method: "GET",
    params: { id, endpoint },
  });
}

/** 保存容器健康自愈策略 */
export function saveContainerHealPolicy(policy: ContainerHealPolicy) {
  return request<ContainerHealPolicy>({
    url: "/manager/container/container_heal_policy",
    method: "POST",
    data: policy,
  });
}

/** LXC 快照列表 */
export function listLXCSnapshots(container: string) {
  return request<LXCSnapshot[]>({
    url: "/manager/container/lxc_snapshots",
    method: "GET",
    params: { container },
    timeout: 120000,
  });
}

/** 创建 LXC 快照（运行中的容器会短暂停机并自动恢复） */
export function createLXCSnapshot(container: string) {
  return request<LXCSnapshot>({
    url: "/manager/container/lxc_snapshot_create",
    method: "POST",
    data: { container },
    timeout: 180000,
  });
}

/** 恢复 LXC 快照（覆盖当前容器内容） */
export function restoreLXCSnapshot(container: string, name: string) {
  return request<void>({
    url: "/manager/container/lxc_snapshot_restore",
    method: "POST",
    data: { container, name },
    timeout: 180000,
  });
}

/** 删除 LXC 快照 */
export function removeLXCSnapshot(container: string, name: string) {
  return request<void>({
    url: "/manager/container/lxc_snapshot_remove",
    method: "POST",
    data: { container, name },
    timeout: 180000,
  });
}

/** 从宿主机目录构建镜像（后台任务，返回 task_id）。 */
export function buildDockerImage(options: ImageBuildOptions) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_build",
    method: "POST",
    data: options,
  });
}

/** 使用 Trivy 扫描镜像漏洞（后台任务，结果写入任务 result）。 */
export function scanDockerImage(options: ImageScanOptions) {
  return request<{ task_id: string }>({
    url: "/manager/container/image_scan",
    method: "POST",
    data: options,
  });
}
