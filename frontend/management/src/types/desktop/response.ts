/**
 * 宿主机远程桌面域响应类型
 *
 * 对应后端 /desktop/status 与 /desktop/ticket：
 * - 桌面等价于「坐在物理机前」，准入复用 [terminal] allow_ips（见 /desktop/access，
 *   结构与 /ssh/terminal_access 一致，故直接复用 SSHTerminalAccess 类型）
 */

/** 环境自检单项状态 */
export type DesktopCheckStatus = "ok" | "warn" | "fail";

/** 环境自检单项（运行环境 / 桌面会话 / 屏幕采集 / 远程桌面网关 / 画面链路） */
export interface DesktopCheck {
  /** 检查项标识 */
  key: string;
  /** 检查项名称 */
  label: string;
  /** 结果状态 */
  status: DesktopCheckStatus;
  /** 结果说明 */
  message: string;
  /** 失败时的可执行修复提示 */
  hint?: string;
}

/** 远端桌面会话类型 */
export type DesktopSessionType = "x11" | "wayland" | "none";

/** 远程桌面环境自检结果（GET /desktop/status） */
export interface DesktopStatus {
  /** 配置是否启用（[desktop] enabled） */
  enabled: boolean;
  /** 当前环境是否可建立桌面会话 */
  available: boolean;
  /** 目标 X11 显示号 */
  display: string;
  /** 桌面会话类型 */
  session_type: DesktopSessionType;
  /** 远程桌面网关地址 */
  guacd_addr: string;
  /** 屏幕采集地址（面板视角：探测与拉起 x11vnc 用它） */
  vnc_addr: string;
  /** guacd 视角的采集地址（容器化 guacd 时与 vnc_addr 不同） */
  vnc_addr_for_guacd?: string;
  /** 不可用时的汇总原因 */
  reason?: string;
  /** 逐项自检结果 */
  checks: DesktopCheck[];
}

/** 一次性桌面连接票据（POST /desktop/ticket） */
export interface DesktopTicket {
  /** 一次性连接票据（60 秒有效） */
  ticket: string;
  /** 票据过期时间（Unix 秒） */
  expires_at: number;
}

/** 一键快捷配置中的单个依赖组件 */
export interface DesktopSetupComponent {
  /** 组件标识 */
  key: string;
  /** 组件名称 */
  label: string;
  /** 是否为远程桌面必需 */
  required: boolean;
  /** 当前是否已满足（任务会跳过已满足项） */
  installed: boolean;
  /** 用途说明 */
  description: string;
  /** 实际会执行的命令（确认弹窗展示用；由应用商店提供的组件为空） */
  commands: string[];
  /** 大致体积（MB），仅桌面环境较大 */
  weight_mb?: number;
  /** 应用商店应用标识（非空表示由商店提供，前端据此跳转安装页） */
  store_ident?: string;
}

/** 一键快捷配置预检计划（GET /desktop/setup/plan） */
export interface DesktopSetupPlan {
  /** 是否支持快捷配置（Debian/Ubuntu + apt + root） */
  supported: boolean;
  /** 面板是否以 root 运行 */
  root: boolean;
  /** 发行版名称 */
  os_name: string;
  /** 发行版族（debian / ubuntu / rhel / other） */
  os_family: string;
  /** 不支持时的原因（按钮禁用文案来源） */
  reason?: string;
  /** 将写入的配置文件路径（空表示纯环境变量形态） */
  config_file?: string;
  /** 组件清单（含命令与已装状态） */
  components: DesktopSetupComponent[];
  /** 风险提示（体积 / 显示管理器 / 商店引导等） */
  warnings?: string[];
}

/** 创建配置任务的入参（POST /desktop/setup） */
export interface DesktopSetupRequest {
  /** 忽略已装状态强制重装 */
  force?: boolean;
}

/** 创建配置任务响应（POST /desktop/setup） */
export interface DesktopSetupResult {
  /** 后台任务 ID（交给 TaskProgress 轮询） */
  task_id: string;
  /** 同步回带的计划 */
  plan: DesktopSetupPlan;
}

/** 远程桌面连接参数（GET /desktop/config） */
export interface DesktopConfig {
  /** 是否启用远程桌面 */
  enabled: boolean;
  /** X11 显示号（:0、:1 …） */
  display: string;
  /** 采集地址（面板视角，本机 host:port） */
  vnc_addr: string;
  /** guacd 视角采集地址（留空沿用 vnc_addr） */
  vnc_addr_for_guacd: string;
  /** guacd 地址 */
  guacd_addr: string;
  /** 未监听时是否由面板拉起 x11vnc */
  auto_start_vnc: boolean;
  /** 是否已配置 VNC 口令（不回传明文） */
  vnc_password_set: boolean;
}

/** 保存连接参数（POST /desktop/config） */
export interface DesktopConfigUpdate {
  enabled: boolean;
  display: string;
  vnc_addr: string;
  vnc_addr_for_guacd: string;
  guacd_addr: string;
  auto_start_vnc: boolean;
  /** 留空/不传 = 不修改 */
  vnc_password?: string;
}
