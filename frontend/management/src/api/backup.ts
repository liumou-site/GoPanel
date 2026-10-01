/**
 * 全量数据导出/导入 API
 *
 * 对应后端 /api/backup：
 * - 导出：打包 data/（sqlite、证书、上传等）+ config/config.toml 为 ZIP 流式下载
 * - 导入：上传此前导出的 ZIP，解压覆盖运行期数据与配置，重启面板后生效
 */
import { request, requestBlobWithHeaders } from "@/api/client";

/** 导出全量数据（ZIP 附件）。 */
export function exportAllData() {
  return requestBlobWithHeaders({
    url: "/backup/export",
    method: "GET",
    timeout: 300000,
  }).then((res) => res.blob);
}

/** 导入全量数据（上传 ZIP）。 */
export function importAllData(formData: FormData) {
  return request<{ message: string; restart: boolean }>({
    url: "/backup/import",
    method: "POST",
    data: formData,
    timeout: 300000,
    requestOptions: { joinTime: false },
  });
}
