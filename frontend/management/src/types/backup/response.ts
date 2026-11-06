/**
 * 备份中心响应类型
 */

/** 备份账号（凭据脱敏） */
export interface BackupAccount {
  id: number;
  name: string;
  type: "LOCAL" | "S3";
  endpoint: string;
  region: string;
  bucket: string;
  root_path: string;
  access_key_masked: string;
  has_credential: boolean;
  path_style: boolean;
  enabled: boolean;
  status: "unknown" | "success" | "failed";
  status_msg: string;
  remark: string;
  created: number;
}

/** 备份记录 */
export interface BackupRecord {
  id: number;
  plan_id: number;
  account_id: number;
  account_ids: string;
  trigger: "manual" | "plan";
  target_type: "app" | "database" | "directory";
  target_id: number;
  target_name: string;
  detail_name: string;
  file_name: string;
  size: number;
  status: "waiting" | "running" | "success" | "failed";
  message: string;
  task_id: string;
  created: number;
}

/** 记录视图（追加账号名 / 计划名） */
export interface BackupRecordView extends BackupRecord {
  account_name: string;
  plan_name: string;
}

/** 备份计划 */
export interface BackupPlan {
  id: number;
  name: string;
  target_type: "app" | "database" | "directory";
  target_ids: string;
  spec: string;
  account_ids: string;
  retention: number;
  retry: number;
  enabled: boolean;
  running: boolean;
  last_run_at: number;
  last_status: string;
  last_message: string;
  next_run_at: number;
  remark: string;
  target_count: number;
  account_cnt: number;
}

/** 可备份目标 */
export interface BackupTarget {
  id: number;
  name: string;
  detail: string;
}

/** 概览统计 */
export interface BackupStats {
  total: number;
  success: number;
  failed: number;
  total_size: number;
  last_backup_at: number;
}

/** 连通性测试结果 */
export interface TestResult {
  ok: boolean;
  message: string;
}
