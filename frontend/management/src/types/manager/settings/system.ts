/** 系统设置 — 主机名 / 时区 / 时间同步（/manager/settings/hostname|timezone|time_sync） */

/** 主机名视图 */
export interface SystemHostnameInfo {
  /** 静态主机名（/etc/hostname，持久） */
  static: string;
  /** 瞬态主机名（内核当前值，重启后回落为静态名） */
  transient: string;
  /** pretty 主机名（可含空格，可为空） */
  pretty: string;
  /** 静态与瞬态是否一致 */
  applied: boolean;
  /** 环境提示（如 /etc/hosts 旧主机名已同步替换） */
  warnings: string[];
}

/** 时区视图 */
export interface SystemTimezoneInfo {
  /** 当前时区（IANA 名称，如 Asia/Shanghai） */
  current: string;
  /** /etc/localtime 是否已指向该时区 */
  applied: boolean;
}

/** 时间同步配置与最近同步记录 */
export interface SystemTimeSyncSettings {
  /** NTP 服务器列表（默认 ntp.aliyun.com，可自定义） */
  servers: string[];
  /** 最近一次成功同步使用的服务器 */
  last_server: string;
  /** 最近一次同步时的时钟偏移（毫秒，正值 = 本机慢） */
  offset_ms: number;
  /** 最近一次成功同步时间（空 = 尚未同步过） */
  last_sync: string;
  /** 最近修改时间（Unix 秒） */
  updated_at: number;
}

/** 时间与同步状态视图 */
export interface SystemTimeState {
  /** 本机当前时间（本地时区） */
  now: string;
  /** 当前 UTC 时间 */
  utc: string;
  /** 当前时区 */
  timezone: string;
  /** 系统 NTP 自动同步是否开启 */
  ntp_active: boolean;
  /** 系统 NTP 服务（systemd-timesyncd / chronyd 等，空 = 未知） */
  ntp_service: string;
  /** 已保存的同步配置与最近同步记录 */
  settings: SystemTimeSyncSettings;
  /** 环境提示 */
  warnings: string[];
}

/** NTP 连通性测试结果 */
export interface SystemTimeSyncTestResult {
  /** 被测试的服务器 */
  server: string;
  /** 是否查询成功 */
  ok: boolean;
  /** 本机与服务器时间偏移（毫秒，正值 = 本机慢） */
  offset_ms: number;
  /** 查询往返耗时（毫秒） */
  rtt_ms: number;
  /** 失败原因（失败时非空） */
  error?: string;
}
