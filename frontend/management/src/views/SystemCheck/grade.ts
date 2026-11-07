/** 体检等级 / 类别的展示口径（体检页与首页卡片共用，避免两处文案走样） */

import type {
  SystemCheckCategory,
  SystemCheckGrade,
} from "@/types/system/response";

/**
 * 等级 → 展示名与主色（首页卡片、体检页评分卡同源）。
 *
 * 色值走 global.css 的设计系统变量（明暗主题同值）；消费方是 Tag / Badge /
 * Progress 这类面状元素，CSS 变量可直接生效。unknown 无对应设计变量，
 * 保留中性灰（明暗两套背景都可读）。
 */
export const gradeMeta: Record<
  SystemCheckGrade,
  { text: string; color: string; tip: string }
> = {
  excellent: {
    text: "优秀",
    color: "var(--success)",
    tip: "没有需要处理的问题",
  },
  good: { text: "良好", color: "var(--accent-2)", tip: "有建议处理项，不紧急" },
  pass: {
    text: "及格",
    color: "var(--warning)",
    tip: "存在必须处理项，尽快安排",
  },
  fail: { text: "不及格", color: "var(--danger)", tip: "问题集中在关键类别" },
  unknown: { text: "未知", color: "#8c8c8c", tip: "采集降级，无法给出分值" },
};

/** 取等级展示信息（未知等级回落 unknown，不抛错） */
export function gradeOf(grade: SystemCheckGrade | undefined) {
  return gradeMeta[grade ?? "unknown"] ?? gradeMeta.unknown;
}

/** 类别 → 展示名（评分维度与明细表共用） */
export const categoryText: Record<string, string> = {
  firewall: "防火墙",
  fstab: "挂载持久化",
  disk: "磁盘容量",
  inode: "inode",
  boot: "ESP / 引导",
  log: "日志",
  docker: "容器",
  system: "系统",
};

/** 取类别展示名（后端将来新增类别时不至于渲染成空白格子） */
export function categoryLabel(category: SystemCheckCategory | string): string {
  return categoryText[category] ?? category;
}
