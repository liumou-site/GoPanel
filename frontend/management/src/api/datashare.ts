/** 系统设置 — 数据共享 API（安装统计上报开关与统计端地址） */

import { request } from "@/api/client";
import type {
  DataShareStatus,
  SaveDataShareParams,
} from "@/types/manager/settings/datashare";

/** 查询数据共享状态 */
export function getDataShareStatus() {
  return request<DataShareStatus>({
    url: "/manager/settings/datashare",
    method: "GET",
  });
}

/** 保存数据共享设置（开启后立即恢复上报循环） */
export function saveDataShareSettings(data: SaveDataShareParams) {
  return request<DataShareStatus>({
    url: "/manager/settings/datashare",
    method: "POST",
    data,
  });
}

/** 立即上报一次（验证地址与连通性） */
export function reportDataShareNow() {
  return request<DataShareStatus>({
    url: "/manager/settings/datashare/report",
    method: "POST",
  });
}
