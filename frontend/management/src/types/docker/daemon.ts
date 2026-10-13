/**
 * Docker 守护进程（daemon.json）配置、安全重启结果与服务日志类型。
 *
 * 从 compose_daemon.ts 拆出：安全重启的结果结构（步骤 / 报告 / 日志）与配置类型
 * 是两条独立的关注点，放一起会让「重启结果长什么样」被配置字段淹没。
 */

/** Docker 守护进程重启的单步记录 */
export interface DockerDaemonRestartStep {
  /** 步骤名（如「备份旧配置」） */
  name: string;
  /** 该步是否成功 */
  ok: boolean;
  /** 该步说明（备份路径 / 失败原因） */
  detail?: string;
  /** 该步耗时（秒） */
  elapsed_seconds: number;
}

/** Docker 服务日志（最近 200 条） */
export interface DockerDaemonLogs {
  /** 日志文本（按时间正序；空表示取不到） */
  lines: string;
  /** 日志来源：journald / /var/log/docker.log（取不到为空） */
  source: string;
  /** 日志行数 */
  line_count: number;
  /** 取不到日志时的说明 */
  note?: string;
}

/**
 * Docker 守护进程安全重启结果。
 *
 * status 的四种取值对应四种现场，界面文案必须区分开：
 * - success：重启成功；
 * - precheck_failed：配置语法不对，**没有动** Docker；
 * - restored：新配置起不来，已还原旧配置并恢复；
 * - failed：还原后仍起不来（must_know），需要人工介入。
 */
export interface DockerDaemonRestartResult {
  /** 结果状态：success / restored / failed / precheck_failed */
  status: "success" | "restored" | "failed" | "precheck_failed";
  /** 最终是否重启成功并恢复就绪 */
  restarted: boolean;
  /** 是否执行过「还原旧配置」动作 */
  restored: boolean;
  /** 需要立即关注（还原后仍失败，Docker 可能不可用） */
  must_know: boolean;
  /** 全流程耗时（秒） */
  elapsed_seconds: number;
  /** 一句话结论 */
  summary: string;
  /** 完整报告（多行文本，可直接复制） */
  report: string;
  /** 本次备份文件路径（无备份为空） */
  backup_path?: string;
  /** 步骤记录 */
  steps: DockerDaemonRestartStep[];
  /** 非阻断提醒（如已废弃字段），重启不因它中止 */
  advisories?: string[];
  /** Docker 服务最近日志 */
  logs: DockerDaemonLogs;
}
