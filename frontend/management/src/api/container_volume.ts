/** Docker 卷管理 API：创建 / 删除 */

import { request } from "@/api/client";
import type {
  DockerVolumeCreateInput,
  DockerVolumeCreateResult,
} from "@/types/container/volume";

/** 创建卷（同名卷已存在时后端直接拒绝，不会静默复用） */
export function createDockerVolume(input: DockerVolumeCreateInput) {
  return request<DockerVolumeCreateResult>({
    url: "/manager/container/volume_create",
    method: "POST",
    data: input,
  });
}

/** 删除卷（被容器占用时由引擎拒绝；force=true 强制删除，数据一并丢失） */
export function removeDockerVolume(
  name: string,
  force = false,
  endpoint?: string,
) {
  return request<void>({
    url: "/manager/container/volume_remove",
    method: "POST",
    params: { name, force, endpoint },
  });
}
