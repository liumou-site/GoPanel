/** 面板镜像池 API（容器管理 → 镜像加速；与 daemon.json 的引擎级加速独立） */

import { request } from "@/api/client";
import type { ImageMirrorSettings } from "@/types/manager/settings/config_files";

/** 查询面板镜像池配置 */
export function getImageMirror() {
  return request<ImageMirrorSettings>({
    url: "/manager/settings/image_mirror",
    method: "GET",
  });
}
