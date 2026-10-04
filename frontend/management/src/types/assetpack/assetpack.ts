/** 资产包（JSON）导入导出类型 */

/** 资产包导出 / 导入载体 */
export interface AssetPackage {
  /** 固定为 gopanel-asset-package */
  kind: string;
  /** 格式版本 */
  version: number;
  /** 导出时间（Unix 秒） */
  exported_at: number;
  /** 分区：表名 → 资产记录 JSON 数组 */
  assets: Record<string, unknown>;
}

/** 单个分区的导入导出统计 */
export interface AssetSectionStat {
  /** 分区键（表名） */
  key: string;
  /** 包内记录数 */
  total: number;
  /** 新增数 */
  created: number;
  /** 更新数 */
  updated: number;
  /** 跳过数（不覆盖且已存在） */
  skipped: number;
}

/** 引用校验问题 */
export interface AssetValidationIssue {
  /** 发现问题的分区 */
  section: string;
  /** 引用字段 */
  field: string;
  /** 缺失的被引用 UUID */
  uuid: string;
}

/** 导入 / 校验结果 */
export interface AssetReport {
  /** 校验是否通过 */
  ok: boolean;
  /** 各分区统计 */
  sections: AssetSectionStat[];
  /** 引用缺失 */
  issues: AssetValidationIssue[];
}
