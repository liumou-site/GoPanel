/** 系统设置 — 镜像站 API（面板拉取镜像时经此加速，与 daemon.json 的引擎级加速独立） */

import { request } from "@/api/client";
import type { SaveImageMirrorParams } from "@/types/manager/settings/request";
import type { ImageMirrorSettings } from "@/types/manager/settings/config_files";

/** 查询镜像站配置 */
export function getImageMirror() {
  return request<ImageMirrorSettings>({
    url: "/manager/settings/image_mirror",
    method: "GET",
  });
}

/** 保存镜像站（留空表示清除，拉取直连） */
export function saveImageMirror(data: SaveImageMirrorParams) {
  return request<ImageMirrorSettings>({
    url: "/manager/settings/image_mirror",
    method: "POST",
    data,
  });
}
