/** 系统设置 — 镜像导出（保存目录与保留时长） */
import { request } from "@/api/client";
import type { ImageExportConfig } from "@/types/manager/settings/image_export";

export function getImageExportSettings() {
  return request<ImageExportConfig>({
    url: "/manager/settings/image_export",
    method: "GET",
  });
}

export function saveImageExportSettings(data: {
  dir: string;
  retention_hours: number;
}) {
  return request<ImageExportConfig>({
    url: "/manager/settings/image_export",
    method: "POST",
    data,
  });
}
