/**
 * 容器导出预览弹窗的状态逻辑（从 ContainersTab 抽出，控制单文件行数）：
 * 拉取单个容器的导出内容（不落盘，交给预览弹窗展示），文本与 Blob 同一次请求返回。
 */
import { reportError } from "@/utils/error";
import { useCallback, useState } from "react";
import { exportDockerContainer } from "@/api/container";
import type { DockerContainerItem } from "@/types/container/response";
import type { DockerExportResult } from "@/api/container";

export function useContainerExport() {
  const [exportTarget, setExportTarget] = useState<DockerContainerItem | null>(
    null,
  );
  const [exportDetail, setExportDetail] = useState<DockerExportResult | null>(
    null,
  );
  const [exportContent, setExportContent] = useState("");
  const [exportLoading, setExportLoading] = useState(false);
  const [exportError, setExportError] = useState("");

  /** 拉取导出内容（文本 + Blob 同次返回，避免预览与下载来自两次生成） */
  const reloadExport = useCallback(async (r: DockerContainerItem) => {
    setExportLoading(true);
    setExportError("");
    try {
      const detail = await exportDockerContainer(r.id);
      setExportDetail(detail);
      setExportContent(await detail.blob.text());
    } catch (err) {
      const reason = reportError(err, "导出容器配置失败");
      setExportDetail(null);
      setExportContent("");
      setExportError(reason);
    } finally {
      setExportLoading(false);
    }
  }, []);

  /** 打开导出预览弹窗 */
  const openExport = (r: DockerContainerItem) => {
    setExportTarget(r);
    setExportDetail(null);
    setExportContent("");
    setExportError("");
    reloadExport(r);
  };

  /** 关闭并清空内容，避免重开闪旧数据 */
  const closeExport = () => {
    setExportTarget(null);
    setExportDetail(null);
    setExportContent("");
    setExportError("");
  };

  return {
    openExport,
    closeExport,
    reloadExport,
    exportTarget,
    exportDetail,
    exportContent,
    exportLoading,
    exportError,
  };
}
