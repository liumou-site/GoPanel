/** Docker 容器 / 编排日志类型（REST 拉取与 WS 流共用） */

/** 容器 / 编排日志查询参数（REST 拉取与 WS 流共用，参考 1Panel 容器日志） */
export interface DockerLogQuery {
  /** 末尾行数（0 = 全部） */
  tail?: number;
  /** 起始时间：all/24h/4h/1h/10m、RFC3339 或 Unix 秒 */
  since?: string;
  /** 截止时间：RFC3339 或 Unix 秒 */
  until?: string;
  /** 是否显示守护进程时间戳 */
  timestamps?: boolean;
  /** 是否持续追踪（仅 WS 流生效） */
  follow?: boolean;
}

/** 容器日志（REST 一次性拉取） */
export interface DockerLogsResult {
  /** 下行数据：日志文本 */
  logs: string;
  /** 下行数据：是否因累计大小上限被截断 */
  truncated?: boolean;
}

/** 编排项目日志聚合 */
export interface DockerComposeLogs {
  /** 下行数据：聚合日志文本（多容器每行带 [容器名] 前缀） */
  logs: string;
  /** 下行数据：是否因累计大小上限被截断 */
  truncated?: boolean;
}

/** 日志流一次性票据（60 秒有效） */
export interface DockerLogStreamTicket {
  ticket: string;
  expires_at: number;
}

/** WS 日志流服务端帧 */
export interface DockerLogFrame {
  /** start 确认配置 / line 单行日志 / error 流错误 / end 流结束 / ping 保活 */
  event: "start" | "line" | "error" | "end" | "ping";
  /** line 为日志行内容；error 为说明 */
  data?: string;
  /** 来源容器名（编排多容器合流时有值） */
  container?: string;
}
