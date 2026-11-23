/** 系统设置 — 商店设置 API（安装端口默认值 / 应用版本展示数量） */

import { request } from "@/api/client";
import type {
  SaveStoreSettingsParams,
  StoreSettings,
} from "@/types/manager/settings";

/** 查询商店设置 */
export function getStoreSettings() {
  return request<StoreSettings>({
    url: "/manager/settings/store",
    method: "GET",
  });
}

/** 保存商店设置（返回服务端归一化后的配置） */
export function saveStoreSettings(data: SaveStoreSettingsParams) {
  return request<StoreSettings>({
    url: "/manager/settings/store",
    method: "POST",
    data,
  });
}
