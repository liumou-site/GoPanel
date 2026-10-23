/**
 * 宿主机 Web 终端与准入管控类型
 *
 * 从 response.ts 拆出的原因：这两组结构同时被宿主机终端（/ssh/*）与远程桌面
 * （/desktop/access 复用同一份白名单）使用，单独成文比混在 SSH 域响应里清楚。
 */

/** 宿主机 Web 终端一次性票据 */
export interface SSHHostTerminalTicket {
  /** 一次性连接票据（60 秒有效） */
  ticket: string;
  /** 票据过期时间（Unix 秒级时间戳） */
  expires_at: number;
}

/** 宿主机终端访问管控信息（GET /ssh/terminal_access、GET /desktop/access） */
export interface SSHTerminalAccess {
  /** 当前客户端 IP */
  client_ip: string;
  /** 当前来源是否可访问（白名单或安全码任一命中） */
  allowed: boolean;
  /** 当前 IP 是否在白名单内 */
  ip_allowed: boolean;
  /** 不可访问时的提示 */
  reason?: string;
  /** 生效配置文件路径（白名单所在文件） */
  config_file: string;
  /** 当前白名单条目（shell 修改后数秒内自动生效） */
  allow_ips: string[];
  /** 已忽略条目（0.0.0.0 / :: 等任意来源写法，等价放行所有来源） */
  ignored_ips?: string[];
  /** 是否已配置白名单（false = 白名单不放行任何来源） */
  configured: boolean;
  /** 该功能是否支持安全码通道（宿主机终端支持；远程桌面仅白名单） */
  security_available: boolean;
  /** 是否已设置安全码（未设置时只能走 IP 白名单） */
  security_code_set: boolean;
  /** 本次会话是否已通过安全码校验（30 分钟内免重复输入） */
  security_verified: boolean;
}

/** 宿主机终端安全码状态（GET /ssh/terminal_security） */
export interface SSHTerminalSecurity {
  /** 是否已设置安全码（false = 只能用 IP 白名单准入） */
  has_code: boolean;
  /** 本次会话是否已通过安全码校验 */
  verified: boolean;
  /** 当前请求若要打开终端是否必须输入安全码 */
  required: boolean;
  /** 安全码最近更新时间（Unix 秒，未设置时为 0） */
  updated_at: number;
}
