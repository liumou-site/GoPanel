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

/** 镜像加速源的标签（如「CloudFlare」「需登陆」） */
export interface DockerMirrorSourceTag {
  /** 标签文本 */
  name: string;
  /** 标签颜色（十六进制，可选） */
  color?: string;
}

/** 单个可用镜像加速源（来自 status.anye.xyz/status/hub） */
export interface DockerMirrorSource {
  /** 名称（如「毫秒镜像（免费版）」） */
  name: string;
  /** 完整地址（如 https://docker.1ms.run） */
  url: string;
  /** 标签列表 */
  tags: DockerMirrorSourceTag[];
  /** public / private / login */
  access: string;
  /** 是否允许被选用（官方源不可选） */
  selectable: boolean;
  /** 是否为 Docker Hub 官方源 */
  official: boolean;
  /** online / offline（上游最近一次检测） */
  status: string;
  /** 上游最近检测时间（文本） */
  last_check: string;
}

/** 加速源查询结果（列表 + 获取时间；fetched_at 为 0 表示从未获取成功） */
export interface DockerMirrorSourcesResult {
  /** 加速源列表 */
  items: DockerMirrorSource[];
  /** 获取时间（Unix 秒） */
  fetched_at: number;
  /** 数据来源官网地址（前端展示跳转入口，如 https://status.anye.xyz） */
  source_url?: string;
  /** 本次数据的原始请求地址 */
  upstream_url?: string;
  /** 上游 HTTP 状态码（0 表示没拿到响应） */
  upstream_status?: number;
  /** 上游响应原文（后端截断后），成功失败都有值 */
  raw_response?: string;
  /** 后端记录的原始错误（请求失败 / HTTP 非 200 / 解析失败 / 为空） */
  raw_error?: string;
  /** 本次数据是否取自缓存（此时 raw_error 说明上次失败原因） */
  from_cache?: boolean;
}

/** 加速源与当前两种加速配置（面板加速 / 系统加速） */
export interface DockerMirrorSourcesView extends DockerMirrorSourcesResult {
  /** 面板加速实际使用的镜像池（按拉取尝试顺序；并行竞速 / 串行兜底共用） */
  panel_mirrors?: string[];
  /** 镜像池是否全部来自自动挑选（在线且免登录），而非用户手动指定 */
  panel_mirror_auto?: boolean;
  /** 系统加速当前 daemon.json registry-mirrors */
  system_mirrors: string[];
  /** 面板拉取策略：parallel（并行多站，默认）/ serial（串行兜底） */
  pull_strategy: string;
}
