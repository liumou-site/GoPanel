/** 病毒扫描（ClamAV）域类型，对应后端 /virus 接口 */

/** 引擎探测与运行状态 */
export interface VirusEngineStatus {
  installed: boolean;
  online: boolean;
  /** container / host / remote */
  mode: string;
  address: string;
  container: string;
  version: string;
  signature_version: string;
  signature_date: string;
  signature_age_days: number;
  signature_stale: boolean;
  defs_dir: string;
  defs_size: number;
  error: string;
}

/** 扫描设置 */
export interface VirusSettings {
  id?: number;
  enabled: string;
  upload_scan: string;
  quarantine: string;
  /** reject / skip */
  oversize_policy: string;
  max_file_mb: number;
  concurrency: number;
  engine_address: string;
  scan_path: string;
  /** HH:MM */
  scan_time: string;
  schedule_enabled: string;
  last_auto_date?: string;
  created?: number;
  updated?: number;
}

export interface VirusStatus {
  engine: VirusEngineStatus;
  settings: VirusSettings;
  scan_count: number;
  today_scan_count: number;
  quarantine_count: number;
  infected_total: number;
  last_scan_at: number;
  last_scan_status: string;
  last_scan_target: string;
  last_scan_infected: number;
  upload_scan_enabled: boolean;
}

export interface VirusScanItem {
  id: number;
  task_id: string;
  target: string;
  /** manual / schedule / upload / startup */
  source: string;
  /** pending / running / done / failed / canceled */
  status: string;
  files: number;
  infected: number;
  skipped: number;
  quarantined: number;
  bytes: number;
  message: string;
  started: number;
  finished: number;
  created: number;
}

export interface VirusFindingItem {
  id: number;
  scan_id: number;
  path: string;
  signature: string;
  size: number;
  /** quarantine / report */
  action: string;
  quarantine_id: number;
  source: string;
  created: number;
}

export interface VirusQuarantineItem {
  id: number;
  original_path: string;
  stored_path: string;
  signature: string;
  size: number;
  /** quarantined / restored / deleted */
  status: string;
  source: string;
  created: number;
  restored_at: number;
}

export interface VirusScanDetail {
  scan: VirusScanItem;
  findings: VirusFindingItem[];
}

export interface VirusStartResult {
  task_id: string;
  scan_id: number;
}
