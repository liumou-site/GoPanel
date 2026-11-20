/**
 * systemd 原生服务管理 API
 *
 * 对应后端 /manager/systemd：
 * - GET  /manager/systemd              全部 .service 单元
 * - GET  /manager/systemd/:name        单 unit 详情（status + journalctl）
 * - POST /manager/systemd/:name/:action 生命周期操作
 */
import { request } from "@/api/client";
import type {
  SystemdAction,
  SystemdActionResult,
  SystemdDetail,
  SystemdInventory,
} from "@/types/systemd/response";

/** 全部 systemd .service 单元 */
export function getSystemdUnits() {
  return request<SystemdInventory>({
    url: "/manager/systemd",
    method: "GET",
  });
}

/** 单 unit 详情 */
export function getSystemdDetail(name: string) {
  return request<SystemdDetail>({
    url: `/manager/systemd/${encodeURIComponent(name)}`,
    method: "GET",
  });
}

/** 执行 unit 生命周期操作 */
export function systemdAction(name: string, action: SystemdAction) {
  return request<SystemdActionResult>({
    url: `/manager/systemd/${encodeURIComponent(name)}/${action}`,
    method: "POST",
  });
}
