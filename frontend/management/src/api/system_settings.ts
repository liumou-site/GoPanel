/** 系统设置 API — 主机名 / 时区 / 时间同步（系统设置页使用） */

import { request } from "@/api/client";
import type {
  SystemHostnameInfo,
  SystemTimeState,
  SystemTimeSyncTestTaskResponse,
  SystemTimezoneInfo,
} from "@/types/manager/settings/system";

/** 查询主机名（静态 / 瞬态 / pretty / 一致性） */
export function getSystemHostname() {
  return request<SystemHostnameInfo>({
    url: "/manager/settings/hostname",
    method: "GET",
  });
}

/** 修改主机名（优先 hostnamectl，回退 /etc/hostname + hostname） */
export function setSystemHostname(hostname: string) {
  return request<SystemHostnameInfo>({
    url: "/manager/settings/hostname",
    method: "POST",
    data: { hostname },
  });
}

/** 查询时区（IANA 名称与 /etc/localtime 一致性） */
export function getSystemTimezone() {
  return request<SystemTimezoneInfo>({
    url: "/manager/settings/timezone",
    method: "GET",
  });
}

/** 枚举可用时区（IANA 名称，Asia/Shanghai 置顶、UTC 次之） */
export function listSystemTimezones() {
  return request<string[]>({
    url: "/manager/settings/timezone/list",
    method: "GET",
  });
}

/** 修改时区（须为 zoneinfo 中真实存在的 IANA 名称） */
export function setSystemTimezone(timezone: string) {
  return request<SystemTimezoneInfo>({
    url: "/manager/settings/timezone",
    method: "POST",
    data: { timezone },
  });
}

/** 查询时间与同步状态（本机时间 / 时区 / 系统 NTP / 最近同步记录） */
export function getTimeSyncState() {
  return request<SystemTimeState>({
    url: "/manager/settings/time_sync",
    method: "GET",
  });
}

/** 手动同步时间（servers 留空沿用已保存配置；带值时同时保存为新配置） */
export function applyTimeSync(servers?: string[]) {
  return request<SystemTimeState>({
    url: "/manager/settings/time_sync",
    method: "POST",
    data: servers ? { servers } : {},
  });
}

/** NTP 连通性测试（创建后台任务，返回 task_id 供任务进度轮询） */
export function testNTPServer(server: string) {
  return request<SystemTimeSyncTestTaskResponse>({
    url: "/manager/settings/time_sync/test",
    method: "POST",
    data: { server },
  });
}
