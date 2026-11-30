/** 镜像仓库检测状态展示元数据。 */
export const REGISTRY_STATUS_META: Record<
  string,
  { color: string; text: string }
> = {
  success: { color: "success", text: "检测通过" },
  fail: { color: "error", text: "检测失败" },
  unknown: { color: "default", text: "未检测" },
};
