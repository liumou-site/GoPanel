/**
 * 系统配置（面板设置）导入导出类型
 *
 * 对应后端 /manager/settings/transfer/*：
 * - 导出：可迁移的面板设置 JSON（访问地址 / DNS / 登录背景 / 时间同步 / 镜像站）
 * - 预览：逐项比对后给出 update / same / skip
 * - 导入：应用选中项，失败的项逐条返回原因
 */

/** 单个配置项的预览动作 */
export type TransferAction = "update" | "same" | "skip";

/** 导出源信息（仅展示，导入时不参与判断） */
export interface TransferSource {
  /** 数据库类型 */
  db_type: string;
  /** 操作系统 */
  os: string;
  /** 架构 */
  arch: string;
}

/** 单个配置项的预览结论 */
export interface TransferItem {
  /** 配置项键 */
  key: string;
  /** 中文名 */
  label: string;
  /** 动作：可导入 / 与本机一致 / 跳过 */
  action: TransferAction;
  /** 跳过原因（action=skip 时非空） */
  reason?: string;
  /** 本机当前值摘要 */
  current: string;
  /** 包内值摘要 */
  incoming: string;
  /** 默认是否勾选（仅 update 为 true） */
  selected: boolean;
}

/** 预览结果 */
export interface TransferPlan {
  /** 配置包标识 */
  kind: string;
  /** 配置包版本 */
  version: number;
  /** 导出时间（Unix 秒） */
  exported_at: number;
  /** 导出的面板版本 */
  panel_version: string;
  /** 导出源信息 */
  source: TransferSource;
  /** 逐项结论 */
  items: TransferItem[];
  /** 明确不导出的项及原因 */
  excluded: string[];
  /** 提示（不阻断导入） */
  warnings: string[];
  /** 是否存在可应用项 */
  applicable: boolean;
}

/** 单个配置项的应用失败详情 */
export interface TransferFailure {
  /** 配置项键 */
  key: string;
  /** 中文名 */
  label: string;
  /** 失败 / 未应用原因 */
  reason: string;
}

/** 应用结果 */
export interface TransferResult {
  /** 已应用的配置项键 */
  applied: string[];
  /** 未应用（含失败）项 */
  failed: TransferFailure[];
  /** 提示（如 DNS 落盘被系统托管） */
  warnings: string[];
}
