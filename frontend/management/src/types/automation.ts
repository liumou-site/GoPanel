/** 自动化部署域类型：runner-go 接入 + 应用自动更新 */

export interface RunnerLinkSettings {
  enabled: boolean;
  url: string;
  name: string;
  tags: string;
  capacity: number;
  enrollment_token_set: boolean;
  insecure_skip_verify: boolean;
  updated_at: number;
}

export interface RunnerLinkStatus {
  enabled: boolean;
  registered: boolean;
  connected: boolean;
  runner_id: number;
  state: string;
  last_error: string;
  last_heartbeat: number;
  current_run: string;
  server_version: string;
  last_job_at: number;
  last_job_id: string;
  last_job_result: string;
}

export interface RunnerLinkData {
  settings: RunnerLinkSettings;
  status: RunnerLinkStatus;
}

export interface SaveRunnerLinkPayload {
  enabled: boolean;
  url: string;
  name: string;
  tags: string;
  capacity: number;
  enrollment_token: string;
  insecure_skip_verify: boolean;
}

export interface StoreAutoUpdateSettings {
  enabled: boolean;
  interval_minutes: number;
  updated_at: number;
}

export interface StoreAutoUpdateRecord {
  started_at: number;
  finished_at: number;
  trigger: string;
  checked: number;
  upgradable: number;
  upgraded: string[] | null;
  skipped: string[] | null;
  failed: string[] | null;
  task_id: string;
  message: string;
}

export interface StoreAutoUpdateData {
  settings: StoreAutoUpdateSettings;
  record: StoreAutoUpdateRecord;
  running: boolean;
}

/** 应用更新记录（store_update_record） */
export interface StoreUpdateRecord {
  id: number;
  ident: string;
  app_name: string;
  app_type: string;
  from_version: string;
  to_version: string;
  trigger: string;
  operator: string;
  task_id: string;
  status: string;
  message: string;
  started_at: number;
  finished_at: number;
}

export interface StoreUpdateRecordQuery {
  ident?: string;
  trigger?: string;
  status?: string;
  keyword?: string;
  page?: number;
  size?: number;
}
