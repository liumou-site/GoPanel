/**
 * 资产包（JSON）导入导出 API
 *
 * - GET /assetpack/export：导出全部资产为 JSON 资产包
 * - POST /assetpack/validate：校验包内引用完整性（不落库）
 * - POST /assetpack/import：按 uuid 幂等 upsert（overwrite 控制冲突更新）
 */

import { request, requestBlob } from "@/api/client";
import type { AssetPackage, AssetReport } from "@/types/assetpack/assetpack";

/** 导出资产包为 JSON 文件（Blob） */
export function exportAssetPackage() {
  return requestBlob({
    url: "/assetpack/export",
    method: "GET",
    params: { download: true },
  });
}

/** 校验资产包（上传文件） */
export function validateAssetPackageFile(file: File) {
  const form = new FormData();
  form.append("file", file);
  return request<AssetReport>({
    url: "/assetpack/validate",
    method: "POST",
    data: form,
  });
}

/** 校验资产包（原生 JSON） */
export function validateAssetPackage(pkg: AssetPackage) {
  return request<AssetReport>({
    url: "/assetpack/validate",
    method: "POST",
    data: pkg,
  });
}

/** 导入资产包（上传文件）；overwrite=uuid 冲突时更新，dryRun=仅校验不落库 */
export function importAssetPackageFile(
  file: File,
  opts: { overwrite?: boolean; dryRun?: boolean } = {},
) {
  const form = new FormData();
  form.append("file", file);
  return request<AssetReport>({
    url: "/assetpack/import",
    method: "POST",
    params: {
      overwrite: opts.overwrite ? "true" : "false",
      dry_run: opts.dryRun ? "true" : "false",
    },
    data: form,
  });
}
