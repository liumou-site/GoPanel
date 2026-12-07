/** 镜像导出设置：保存目录、默认目录与保留策略 */
export interface ImageExportConfig {
  /** 自定义保存目录（空表示使用默认目录） */
  dir: string;
  /** 默认保存目录（绝对路径） */
  default_dir: string;
  /** 当前生效目录（绝对路径） */
  effective_dir: string;
  /** 保留时长（小时） */
  retention_hours: number;
  /** 导出文件是否只读（0400） */
  read_only: boolean;
  /** 自动清理间隔（分钟） */
  cleanup_interval_minutes: number;
}
