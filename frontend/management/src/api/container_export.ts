/**
 * 容器配置导出 API：单容器 / 全量导出（自 container.ts 拆分）。
 *
 * 这组接口的响应不是常规 JSON，而是 Blob + 自定义响应头
 * （X-GoPanel-Export-Source 内容来源、Content-Disposition 文件名），
 * 解析逻辑自成一套，因此单独成文件。container.ts 仍原样转出，
 * 既有 `@/api/container` 导入路径不受影响。
 */
import { requestBlobWithHeaders } from "@/api/client";

/** 导出内容来源：compose=原始编排文件原文，derived=逐容器反推 */
export type DockerExportSource = "compose" | "derived";

/** 导出结果（Blob + 内容来源 + 服务端文件名） */
export interface DockerExportResult {
  /** 下行数据：导出的配置文件二进制内容 */
  blob: Blob;
  /** 下行数据：内容来源 compose=原始编排 / derived=逐容器反推 */
  source: DockerExportSource;
  /** 下行数据：服务端 Content-Disposition 建议的文件名（缺失时为空串） */
  filename: string;
}

/**
 * 从 Content-Disposition 响应头解析文件名。
 *
 * 服务端优先给出 RFC 5987 的 `filename*=UTF-8''<百分号编码>`（中文容器名也可用），
 * 没有时退回 ASCII 的 `filename="..."`；两者都没有返回空串（调用方自行兜底命名）。
 */
function parseFilename(disposition?: string): string {
  if (!disposition) return "";
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
  if (utf8?.[1]) {
    try {
      return decodeURIComponent(utf8[1].trim());
    } catch {
      // 编码非法（非预期响应）时退回 ASCII 名，不抛异常打断导出
    }
  }
  const ascii = /filename="?([^";]+)"?/i.exec(disposition);
  return ascii?.[1]?.trim() ?? "";
}

/**
 * 导出单个容器配置。
 * 容器由 compose 编排创建时返回**完整原始 yml**（含项目内全部服务），
 * 否则返回逐容器反推的 compose；
 * 来源见响应头 X-GoPanel-Export-Source，文件名见 Content-Disposition
 * （下载与预览共用同一次请求结果，避免两次导出内容不一致）。
 */
export async function exportDockerContainer(
  id: string,
): Promise<DockerExportResult> {
  const { blob, headers } = await requestBlobWithHeaders({
    url: "/manager/container/container_export",
    method: "GET",
    params: { id },
  });
  return {
    blob,
    source:
      headers["x-gopanel-export-source"] === "compose" ? "compose" : "derived",
    filename: parseFilename(headers["content-disposition"]),
  };
}

/**
 * 全量导出容器配置为 ZIP。
 */
export function exportAllDockerContainers() {
  return requestBlobWithHeaders({
    url: "/manager/container/container_export_all",
    method: "GET",
    timeout: 180000,
  }).then((res) => res.blob);
}
