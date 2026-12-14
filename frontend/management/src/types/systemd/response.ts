/** systemd 原生服务管理接口类型（对应 /manager/systemd） */

/** 可对 unit 执行的生命周期操作 */
export type SystemdAction =
  "start" | "stop" | "restart" | "reload" | "enable" | "disable";

/** 单个 systemd service unit 的列表态 */
export interface SystemdUnit {
  name: string;
  description: string;
  load_state: string;
  active_state: string;
  sub_state: string;
  unit_file_state: string;
  enabled: boolean;
  running: boolean;
  failed: boolean;
  actionable: boolean;
}

/** systemd 服务总览 */
export interface SystemdInventory {
  systemd: boolean;
  hint: string;
  warning: string;
  units: SystemdUnit[];
  /** 全部 .timer 定时任务单元 */
  timers: SystemdTimer[];
}

/** 单个 systemd .timer 定时任务单元的列表态 */
export interface SystemdTimer {
  name: string;
  description: string;
  active_state: string;
  sub_state: string;
  unit_file_state: string;
  enabled: boolean;
  /** 定时器是否处于激活（挂起等待）状态 */
  active: boolean;
  /** 调度表达式（OnCalendar: … / OnUnitActiveSec: …） */
  schedule: string;
  /** 下次触发时间 */
  next_elapse: string;
  /** 上次触发时间 */
  last_trigger: string;
  /** 到点触发的 .service 单元 */
  triggers_unit: string;
  actionable: boolean;
}

/** 单 unit 详情（属性 + status 原始输出 + journal 日志） */
export interface SystemdDetail {
  unit: SystemdUnit;
  fragment_path: string;
  drop_in_paths: string;
  main_pid: number;
  service_type: string;
  exec_start: string;
  active_since: string;
  result: string;
  exec_main_status: number;
  status_text: string;
  logs: string;
  /** timer 定时任务的调度表达式（service 为空） */
  schedule: string;
  /** timer 到点触发的 .service 单元（service 为空） */
  triggers_unit: string;
}

/** 生命周期操作结果 */
export interface SystemdActionResult {
  unit: string;
  action: SystemdAction;
  output: string;
  status: SystemdUnit | null;
}
