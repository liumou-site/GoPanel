/** 镜像扫描动作：创建后台任务并交给进度弹窗 */
import { message } from "antd";
import { exportDockerImage, scanDockerImage } from "@/api/container";
import type { DockerImageItem } from "@/types/container/response";
import { reportError } from "@/utils/error";

export async function startImageScan(
  row: DockerImageItem,
  openTask: (taskId: string, title: string) => void,
) {
  const ref = row.tags?.[0] || row.id;
  try {
    const { task_id } = await scanDockerImage({
      image: ref,
      endpoint: row.endpoint,
      severities: ["CRITICAL", "HIGH", "MEDIUM"],
    });
    openTask(task_id, `扫描镜像：${ref}`);
  } catch (err) {
    message.error(reportError(err, "创建漏洞扫描任务失败"));
  }
}

/** 创建镜像导出任务：后台生成 tar，成功后可在任务弹窗或任务中心下载 */
export async function startImageExport(
  row: DockerImageItem,
  openTask: (task: { id: string; title: string }) => void,
) {
  const ref = row.tags?.[0] || row.id;
  try {
    const { task_id } = await exportDockerImage(ref, row.endpoint);
    openTask({ id: task_id, title: `导出镜像：${ref}` });
  } catch (err) {
    message.error(reportError(err, "创建镜像导出任务失败"));
  }
}
