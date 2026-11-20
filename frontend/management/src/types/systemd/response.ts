/** systemd 原生服务管理接口类型（对应 /manager/systemd） */

/** 可对 unit 执行的生命周期操作 */
export type SystemdAction =
  | "start"
  | "stop"
  | "restart"
  | "reload"
  | "enable"
  | "disable";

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
}

/** 生命周期操作结果 */
export interface SystemdActionResult {
  unit: string;
  action: SystemdAction;
  output: string;
  status: SystemdUnit | null;
}
