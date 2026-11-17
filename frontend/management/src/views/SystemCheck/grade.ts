/** 体检等级 / 类别的展示口径（体检页与首页卡片共用，避免两处文案走样） */

import type {
  SystemCheckCategory,
  SystemCheckGrade,
} from "@/types/system/response";

/**
 * 等级 → 展示名 / 主色 / 标签语义色。
 *
 * `color` 用于 Progress、Badge 这类直接吃 CSS 的组件，走设计系统变量；
 * `tagColor` 专供 Ant Design Tag：Tag 会用 FastColor 解析 `color`，
 * 传 `var(--xxx)` 会解析失败并退回白底（暗色主题下尤其突兀），
 * 因此这里改用 success / processing / warning / error / default 语义色，
 * 由 AntD 按明暗主题生成对应底色与文字色。
 */
export const gradeMeta: Record<
  SystemCheckGrade,
  { text: string; color: string; tagColor: string; tip: string }
> = {
  excellent: {
    text: "优秀",
    color: "var(--success)",
    tagColor: "success",
    tip: "没有需要处理的问题",
  },
  good: {
    text: "良好",
    color: "var(--accent-2)",
    tagColor: "processing",
    tip: "有建议处理项，不紧急",
  },
  pass: {
    text: "及格",
    color: "var(--warning)",
    tagColor: "warning",
    tip: "存在必须处理项，尽快安排",
  },
  fail: {
    text: "不及格",
    color: "var(--danger)",
    tagColor: "error",
    tip: "问题集中在关键类别",
  },
  unknown: {
    text: "未知",
    color: "#8c8c8c",
    tagColor: "default",
    tip: "采集降级，无法给出分值",
  },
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
