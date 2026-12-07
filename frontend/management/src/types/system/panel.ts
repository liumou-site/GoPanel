/** 主程序（面板进程）运行信息 */
export interface PanelRuntime {
  version: string;
  commit: string;
  build_time: string;
  package: string;
  go_version: string;
  os: string;
  arch: string;
  pid: number;
  start_time: number;
  uptime_sec: number;
  /** CPU 占用（%，多核可超 100，相邻请求间增量采样） */
  cpu_percent: number;
  goroutines: number;
  threads: number;
  /** 常驻内存（MB） */
  rss_mb: number;
  heap_alloc: number;
  heap_sys: number;
  gc_count: number;
  gc_pause_ms: number;
}
