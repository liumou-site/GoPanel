/** 系统设置 — 访问地址 API（已安装应用端口点击跳转的 URL 拼接） */

import { request } from "@/api/client";
import type { SaveAccessParams } from "@/types/manager/settings/request";
import type { AccessSettings } from "@/types/manager/settings/config_files";

/** 查询访问地址配置 */
export function getAccessSettings() {
  return request<AccessSettings>({
    url: "/manager/settings/access",
    method: "GET",
  });
}

/** 保存访问地址（留空表示清除） */
export function saveAccessSettings(data: SaveAccessParams) {
  return request<AccessSettings>({
    url: "/manager/settings/access",
    method: "POST",
    data,
  });
}
