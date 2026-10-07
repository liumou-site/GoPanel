/** Docker 容器写操作 API（生命周期动作 / 重命名 / 提交为镜像） */

import { request } from "@/api/client";

/** 容器生命周期动作：start / stop / restart / pause / unpause / remove */
export function dockerContainerAction(id: string, action: string) {
  return request<void>({
    url: "/manager/docker/container_action",
    method: "POST",
    params: { id, action },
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
