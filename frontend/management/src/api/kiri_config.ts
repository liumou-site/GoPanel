/** Kiri 引擎专属配置 API（仅 Kiri 模式下可用） */

import { request } from "@/api/client";
import type {
  KiriConfig,
  SaveKiriConfigParams,
} from "@/types/container/kiri_config";

/** 读取 Kiri 镜像源、不安全仓库与安全策略配置 */
export function getKiriConfig() {
  return request<KiriConfig>({
    url: "/manager/container/kiri_config",
    method: "GET",
  });
}

/** 保存 Kiri 配置（Kiri 自动热加载，无需重启） */
export function saveKiriConfig(data: SaveKiriConfigParams) {
  return request<KiriConfig>({
    url: "/manager/container/kiri_config",
    method: "PUT",
    data,
  });
}
