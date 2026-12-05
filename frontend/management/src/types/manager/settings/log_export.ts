/** 系统设置 — 运行日志导出（/manager/settings/log_export） */

/** 待打包的日志文件 */
export interface LogExportFile {
  /** 包内条目名（即日志目录内的文件名） */
  name: string;
  /** 文件作用与主要记录内容 */
  description: string;
  /** 字节数 */
  size: number;
  /** 最后修改时间（Unix 秒） */
  mod_time: number;
}

/** 日志目录现状与本次导出的收录清单 */
export interface LogExportStatus {
  /** 当前日志目录 */
  dir: string;
  /** 主日志文件名 */
  log_file: string;
  /** 单文件轮转上限（MB） */
  max_mb: number;
  /** 终端日志级别 */
  level: string;
  /** 文件日志级别 */
  file_level: string;
  /** 本次导出会收录的文件（后端可能给 null，渲染前先归一化） */
  files: LogExportFile[] | null;
  /** 收录文件总字节数 */
  total_size: number;
  /** 未收录的文件与原因（后端可能给 null，渲染前先归一化） */
  excluded: string[] | null;
}
