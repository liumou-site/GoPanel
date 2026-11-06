/**
 * 备份中心请求类型
 */

/** 新增 / 编辑备份账号（凭据留空 = 保持不变） */
export interface AccountPayload {
  name: string;
  type: "LOCAL" | "S3";
  endpoint?: string;
  region?: string;
  bucket?: string;
  root_path?: string;
  access_key?: string;
  secret_key?: string;
  path_style?: boolean;
  remark?: string;
}

/** 手工发起备份 */
export interface BackupCreatePayload {
  target_type: "app" | "database" | "directory";
  target_id?: number;
  target_path?: string;
  db_name?: string;
  excludes?: string[];
  account_ids?: number[];
  remark?: string;
}

/** 发起恢复 */
export interface RestorePayload {
  record_id: number;
  target_dir?: string;
}

/** 新建 / 编辑备份计划 */
export interface PlanPayload {
  name: string;
  target_type: "app" | "database" | "directory";
  target_ids?: string;
  spec: string;
  account_ids?: string;
  retention?: number;
  retry?: number;
  enabled?: boolean;
  remark?: string;
}
