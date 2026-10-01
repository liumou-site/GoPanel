/**
 * 开发通道「构建时间」展示辅助。
 *
 * 开发通道的发布形态是固定标签 dev + 每次覆盖同名附件，版本号恒等，
 * 只能按发布方的最后上传时间判断是否有新构建，因此界面上要把
 * 「当前构建 / 最新构建」两个时间一并摆出来。
 */
import type { UpgradeInfo } from "@/types/upgrade/response";
import { formatDateTime } from "@/utils/format";

/** 开发通道且至少有一个时间可用时，返回「构建时间」展示文案；否则返回空串 */
export function buildTimeText(info: UpgradeInfo | null): string {
  if (!info || info.channel !== "dev") {
    return "";
  }
  const current = info.current_build_at
    ? formatDateTime(info.current_build_at)
    : "";
  const latest = info.latest_built_at
    ? formatDateTime(info.latest_built_at)
    : "";
  if (!current && !latest) {
    return "";
  }
  return `构建时间：当前 ${current || "未知"}${latest ? `，最新 ${latest}` : ""}`;
}
