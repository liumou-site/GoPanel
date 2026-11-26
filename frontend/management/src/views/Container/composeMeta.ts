/** 编排状态 → 展示色与文案（列表与详情共用） */
export const statusMeta: Record<string, { color: string; label: string }> = {
  running: { color: "green", label: "运行中" },
  stopped: { color: "default", label: "已停止" },
  partial: { color: "orange", label: "部分运行" },
};
