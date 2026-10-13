/**
 * 全量数据导出/导入 API
 *
 * 对应后端 /api/backup。两个操作都是**后台任务**：整份 data/ 动辄几百 MB，
 * 远超前端 15 秒的请求超时，同步跑必然「前端超时、服务端还在改数据」。
 * 因此接口只负责创建任务并返回 task_id：
 * - 导出：后台打包 → 任务成功后调 downloadBackup 取 ZIP 产物（保留 24 小时）
 * - 导入：上传包落临时文件 → 后台解压覆盖 → 重启面板后生效
 *
 * 进度与实时日志由任务中心统一提供（任务日志文件 <task_id>_data.task）。
 */
import { request } from "@/api/client";

/** 创建导出任务（返回任务 ID）。 */
export function createExportTask() {
  return request<{ task_id: string }>({
    url: "/backup/export",
    method: "POST",
  });
}

/** 下载导出产物（任务成功后调用，服务端直接给出文件）。 */
export function downloadBackup(taskId: string) {
  const base = `${import.meta.env.BASE_URL || "/"}api`.replace(/\/+/g, "/");
  // 用浏览器原生下载：大文件交给 net/http 流式发送，不经前端内存再转一次
  const url = `${base}/backup/download?task_id=${encodeURIComponent(taskId)}`;
  const a = document.createElement("a");
  a.href = url;
  a.rel = "noopener";
  a.download = "";
  document.body.appendChild(a);
  a.click();
  a.remove();
}

/** 创建导入任务（上传 ZIP，返回任务 ID）。 */
export function createImportTask(formData: FormData) {
  return request<{ task_id: string; message: string; restart: boolean }>({
    url: "/backup/import",
    method: "POST",
    data: formData,
    // 上传本身仍要等：这条请求把包传到服务端（落临时文件），
    // 但解压覆盖已经在后台跑，不会卡住请求
    timeout: 300000,
    requestOptions: { joinTime: false },
  });
}
