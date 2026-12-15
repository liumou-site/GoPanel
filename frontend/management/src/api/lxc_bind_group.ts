/** LXC 宿主机目录绑定组 API。 */
import { request } from "@/api/client";
import type {
  LXCBindGroup,
  LXCBindGroupApplyPreviewResult,
  LXCBindGroupApplyResult,
  LXCBindGroupSaveOptions,
} from "@/types/container/lxc_bind_group";

export function getLXCBindGroups() {
  return request<LXCBindGroup[]>({
    url: "/manager/container/lxc_bind_groups",
    method: "GET",
  });
}

export function saveLXCBindGroup(data: LXCBindGroupSaveOptions) {
  return request<LXCBindGroup>({
    url: "/manager/container/lxc_bind_group_save",
    method: "POST",
    data,
  });
}

export function removeLXCBindGroup(id: number) {
  return request<{ id: number }>({
    url: "/manager/container/lxc_bind_group_remove",
    method: "POST",
    data: { id },
  });
}

export function previewLXCBindGroupApply(data: {
  name: string;
  group_id: number;
}) {
  return request<LXCBindGroupApplyPreviewResult>({
    url: "/manager/container/lxc_bind_group_apply_preview",
    method: "POST",
    data,
  });
}

export function applyLXCBindGroup(data: { name: string; group_id: number }) {
  return request<LXCBindGroupApplyResult>({
    url: "/manager/container/lxc_bind_group_apply",
    method: "POST",
    data,
    timeout: 120000,
  });
}
