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
