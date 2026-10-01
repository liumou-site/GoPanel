/** 系统定时任务（cron）类型定义 */

/** 可管理的 crontab 来源文件 */
export interface CronSource {
  /** 下行数据：文件绝对路径 */
  path: string;
  /** 下行数据：来源类型 user / system / cron_d */
  type: "user" | "system" | "cron_d" | string;
  /** 下行数据：user 型来源的属主用户 */
  user: string;
  /** 下行数据：文件当前是否存在 */
  exists: boolean;
}

/** 单条定时任务 */
export interface CronJob {
  /** 任务标识（列表返回，更新/删除/启停时回传） */
  id: string;
  /** 下行数据：所在 crontab 文件路径 */
  source: string;
  /** 下行数据：来源类型 user / system / cron_d */
  type: string;
  /** 下行数据：执行用户 */
  user: string;
  /** 下行数据：调度表达式（5 段或 @ 形式） */
  schedule: string;
  /** 下行数据：执行命令 */
  command: string;
  /** 下行数据：备注（任务行上方注释） */
  remark: string;
  /** 下行数据：是否启用（禁用 = 行首注释） */
  enabled: boolean;
  /** 下行数据：所在行号（从 1 开始） */
  line: number;
}

/** 定时任务列表结果 */
export interface CronListResult {
  /** 当前环境是否支持（容器部署为 false） */
  available: boolean;
  /** 下行数据：全部任务 */
  jobs: CronJob[];
  /** 下行数据：可管理的来源文件 */
  sources: CronSource[];
  /** 下行数据：任务总数 */
  total: number;
}
