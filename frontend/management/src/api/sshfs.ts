/**
 * SSHFS 挂载管理 API（/sshfs/mounts）。
 *
 * 执行能力来自 sshfs-go SDK（检查 / 挂载 / 卸载可能涉及 ssh 往返，
 * 动作接口放宽超时）。
 */
import { request } from "@/api/client";
import type {
  SSHFSCheckResponse,
  SSHFSMount,
  SSHFSMountUpsert,
  SSHFSTools,
} from "@/types/sshfs";

/** 挂载列表（status 已与本机真实挂载状态对齐） */
export function getSSHFSMounts() {
  return request<{ list: SSHFSMount[]; total: number }>({
    url: "/sshfs/mounts",
    method: "GET",
  });
}

/** 新增挂载配置 */
export function createSSHFSMount(data: SSHFSMountUpsert) {
  return request<SSHFSMount>({ url: "/sshfs/mounts", method: "POST", data });
}

/** 更新挂载配置（密码留空保留原值） */
export function updateSSHFSMount(id: number, data: SSHFSMountUpsert) {
  return request<SSHFSMount>({
    url: `/sshfs/mounts/${id}`,
    method: "PUT",
    data,
  });
}

/** 删除挂载配置（已挂载时后端拒绝，需先卸载） */
export function deleteSSHFSMount(id: number) {
  return request<null>({ url: `/sshfs/mounts/${id}`, method: "DELETE" });
}

/** 执行检查（不挂载），结论落库；返回 {mount, steps} 分步明细 */
export function checkSSHFSMount(id: number) {
  return request<SSHFSCheckResponse>({
    url: `/sshfs/mounts/${id}/check`,
    method: "POST",
    timeout: 0,
  });
}

/** 检查并挂载（主机不通 / 远程目录不存在时失败并落库原因） */
export function mountSSHFS(id: number) {
  return request<SSHFSMount>({
    url: `/sshfs/mounts/${id}/mount`,
    method: "POST",
    timeout: 0,
  });
}

/** 卸载 */
export function unmountSSHFS(id: number) {
  return request<SSHFSMount>({
    url: `/sshfs/mounts/${id}/unmount`,
    method: "POST",
    timeout: 0,
  });
}

/** 本机依赖工具可用性 */
export function getSSHFS() {
  return request<SSHFSTools>({ url: "/sshfs/tools", method: "GET" });
}
