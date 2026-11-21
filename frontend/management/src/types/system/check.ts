/** 体检（system check）相关类型：分值体系 / 报告 / 多节点总览。 */
/** 体检项级别：error 必须处理 / warning 建议处理 / info 提示 / ok 正常 */
export type SystemCheckLevel = "error" | "warning" | "info" | "ok";

/** 体检项类别：挂载持久化 / 防火墙 / 磁盘容量 / inode / ESP / 日志 / 容器 / 系统 */
export type SystemCheckCategory =
  | "fstab"
  | "firewall"
  | "disk"
  | "inode"
  | "boot"
  | "log"
  | "docker"
  | "system";

/** 一条体检结论 */
export interface SystemCheckItem {
  /** 类别 */
  category: SystemCheckCategory;
  /** 级别 */
  level: SystemCheckLevel;
  /** 一句话结论 */
  title: string;
  /** 补充说明（含数值、路径） */
  detail: string;
  /** 关联对象：挂载点 / 设备 / 防火墙实现 */
  target: string;
  /** 处理建议（为空表示无需处理） */
  advice: string;
  /** 面板内可直达的处理路由（为空表示需在宿主机手工处理） */
  tool_call: string;
  /** 可配置动作 kind（journal = journald 日志上限 / docker_log = Docker 容器日志上限）。
   *  非空表示体检页内就有配置弹窗可一步解决，优先于 tool_call 呈现 */
  config?: string;
}

/** journald 日志上限的当前生效配置与占用（体检页「去配置」弹窗预填用） */
export interface JournalConfig {
  /** 生效的日志上限（如 1G；空 = 未配置，默认为分区 10%） */
  system_max_use: string;
  /** 生效的磁盘保留空间（如 1G；空 = 未配置） */
  system_keep_free: string;
  /** SystemMaxUse 生效值的来源文件 */
  conf_file: string;
  /** 面板 drop-in 是否存在（true = 上次是面板写的） */
  managed: boolean;
  /** 命中的日志目录（空 = 未找到） */
  dir: string;
  /** 命中的是 /run/log/journal（tmpfs，重启即丢） */
  volatile: boolean;
  /** 日志目录体积（0 = 未测得） */
  usage_bytes: number;
  /** 人类可读体积（未测得为空） */
  usage: string;
}

/** 体检等级：优秀 / 良好 / 及格 / 不及格 / 未知（采集降级） */
export type SystemCheckGrade =
  "excellent" | "good" | "pass" | "fail" | "unknown";

/** 一个体检类别的分值明细 */
export interface SystemCheckDimension {
  /** 类别 */
  category: SystemCheckCategory;
  /** 该类别得分（100 - 本类扣分） */
  score: number;
  /** 该类别累计扣分（已封顶） */
  penalty: number;
  /** 本类必须处理条数 */
  error: number;
  /** 本类建议处理条数 */
  warning: number;
  /** 本类提示条数 */
  info: number;
  /** 本类是否已触及扣分上限（再看更多同类项不会再降分） */
  capped: boolean;
}

/** 体检总体分值（扣分制 0~100） */
export interface SystemCheckScore {
  /** 总分 0~100 */
  score: number;
  /** 等级 */
  grade: SystemCheckGrade;
  /** 分值是否可用（采集降级时为 false） */
  available: boolean;
  /** 总扣分 */
  deduction: number;
  /** 各维度明细（扣分多的在前） */
  dimensions: SystemCheckDimension[];
  /** 采集降级 */
  unsupported: boolean;
}

/** 宿主机体检报告 */
export interface SystemCheckReport {
  /** 主机名 */
  hostname: string;
  /** 采集时间（Unix 毫秒） */
  collected_at: number;
  /** 全部体检项（error 在前） */
  items: SystemCheckItem[];
  /** error 条数 */
  error: number;
  /** warning 条数 */
  warning: number;
  /** info 条数 */
  info: number;
  /** 是否通过（无 error 且无 warning） */
  healthy: boolean;
  /** 当前系统不支持体检（非 Linux） */
  unsupported: boolean;
  /** 采集受限说明 */
  notes: string[] | null;
  /** 体检总体分值（采集降级时 available=false） */
  score: SystemCheckScore | null;
}

/** 体检来源类型：本机 / 受管节点 */
export type SystemCheckNodeKind = "local" | "node";

/** 一个节点的体检结果（多节点总览） */
export interface SystemCheckNodeResult {
  /** 节点 UUID（本机为空串） */
  uuid: string;
  /** 节点名（本机为「本机」） */
  name: string;
  /** 来源类型 */
  kind: SystemCheckNodeKind;
  /** 采集是否成功 */
  status: boolean;
  /** 失败原因（status=false 时非空） */
  message: string;
  /** 该节点体检报告（失败时为 null） */
  report: SystemCheckReport | null;
}

/** 多节点体检总览 */
export interface SystemCheckNodeSummary {
  /** 各节点结果（分值从低到高，采集失败的排最后） */
  items: SystemCheckNodeResult[];
  /** 参与体检的节点数（含本机） */
  total: number;
  /** 采集失败的节点数 */
  failed: number;
  /** 成功采集的节点数 */
  available: number;
  /** 平均分（不含失败节点） */
  avg_score: number;
  /** 最低分与其节点名 */
  min_score: number;
  min_node: string;
  /** 总览等级（取最低分节点的等级） */
  grade: SystemCheckGrade;
  /** 本轮总览的体检完成时间（Unix 秒，0=未知） */
  collected_at?: number;
}
