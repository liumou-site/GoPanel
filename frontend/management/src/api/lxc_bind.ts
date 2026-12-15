/** LXC 宿主机目录绑定挂载 API。 */
import { request } from "@/api/client";
import type {
  LXCBindMount,
  LXCBindPreviewOptions,
  LXCBindPreviewResult,
} from "@/types/container/lxc_image";

export interface LXCBindResult {
  name: string;
  bind: LXCBindMount;
  restarted: boolean;
}

export function getLXCBinds(name: string) {
  return request<LXCBindMount[]>({
    url: "/manager/container/lxc_container_binds",
    method: "GET",
    params: { name },
  });
}

export function previewLXCBind(data: LXCBindPreviewOptions) {
  return request<LXCBindPreviewResult>({
    url: "/manager/container/lxc_container_bind_preview",
    method: "POST",
    data,
  });
}

export function addLXCBind(data: {
  name: string;
  source: string;
  target: string;
  readonly?: boolean;
}) {
  return request<LXCBindResult>({
    url: "/manager/container/lxc_container_bind_add",
    method: "POST",
    data,
    timeout: 120000,
  });
}

export function removeLXCBind(data: { name: string; source: string }) {
  return request<LXCBindResult>({
    url: "/manager/container/lxc_container_bind_remove",
    method: "POST",
    data,
    timeout: 120000,
  });
}
