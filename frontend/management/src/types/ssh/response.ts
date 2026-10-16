import type { SSHWhitelistEntry } from "./request";
/** 执行环境 */
export interface SSHEnvironment {
  /** 下行数据：sshd_config 路径 */
  config_path: string;
  /** 下行数据：服务名 */
  service_name: string;
  /** 下行数据：是否可用 */
  available: boolean;
  /** 下行数据：是否可重启 */
  can_restart: boolean;
  /** 下行数据：是否可管理 */
  can_manage: boolean;
  /** 下行数据：环境提示 */
  hint: string;
}

/** SSH 服务状态 */
export interface SSHStatus {
  /** 下行数据：是否已安装 */
  installed: boolean;
  /** 下行数据：是否运行中 */
  running: boolean;
  /** 下行数据：是否开机自启 */
  enabled: boolean;
  /** 下行数据：版本号 */
  version: string;
  /** 下行数据：监听端口 */
  port: string;
  /** 下行数据：服务名 */
  service_name: string;
}

export interface SSHStatusResult {
  /** 下行数据：SSH 服务状态 */
  status: SSHStatus;
  /** 下行数据：执行环境 */
  environment: SSHEnvironment;
}

/** authorized_keys 中的一条公钥 */
export interface SSHKey {
  /** 下行数据：公钥ID */
  id: string;
  /** 下行数据：在 authorized_keys 中的行号 */
  line: number;
  /** 下行数据：密钥类型（ssh-rsa 等） */
  type: string;
  /** 下行数据：公钥内容 */
  key: string;
  /** 下行数据：公钥指纹 */
  fingerprint: string;
  /** 下行数据：备注 */
  comment: string;
  /** 下行数据：授权选项 */
  options: string;
  /** 下行数据：是否禁用 */
  disabled: boolean;
}

/** SSH 公钥列表结果（在通用分页形状上追加所属用户/路径/执行环境） */
export interface SSHKeyListResult {
  /** 下行数据：公钥列表 */
  list: SSHKey[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：所属系统用户 */
  user: string;
  /** 下行数据：authorized_keys 路径 */
  path: string;
  /** 下行数据：执行环境 */
  environment: SSHEnvironment;
}

/** 生成/导入的密钥对 */
export interface SSHGeneratedKey {
  /** 下行数据：密钥类型 */
  type: string;
  /** 下行数据：密钥位数 */
  bits: number;
  /** 下行数据：私钥内容（生成时一次性返回，需用户立即保存） */
  private_key: string;
  /** 下行数据：公钥内容 */
  public_key: string;
  /** 下行数据：公钥指纹 */
  fingerprint: string;
  /** 下行数据：备注 */
  comment: string;
}

/** root 登录权限 */
export interface SSHRootLogin {
  /** 下行数据：当前取值 no/prohibit-password/yes */
  value: "no" | "prohibit-password" | "yes";
  /** 下行数据：展示名 */
  label: string;
  /** 下行数据：是否显式配置 */
  explicit: boolean;
  /** 下行数据：默认值 */
  default: string;
  /** 下行数据：是否允许密码登录 */
  password: boolean;
  /** 下行数据：是否允许公钥登录 */
  public_key: boolean;
  /** 下行数据：配置项原文 */
  config: string;
  /** 下行数据：可选值列表 */
  options: { value: string; label: string }[];
}

/** 登录白名单模式 */
export type SSHWhitelistMode = "allow" | "deny" | "off";

export interface SSHWhitelist {
  /** 下行数据：白名单模式 allow/deny/off */
  mode: SSHWhitelistMode;
  /** 下行数据：是否启用 */
  enabled: boolean;
  /** 下行数据：自定义条目 */
  entries: SSHWhitelistEntry[];
  /** 下行数据：系统内置用户名列表 */
  system: string[];
}

/** SSH 登录日志记录 */
export interface SSHLoginRecord {
  /** 下行数据：登录时间（Unix 秒） */
  time: number;
  /** 下行数据：登录时间文本 */
  time_text: string;
  /** 下行数据：登录用户 */
  user: string;
  /** 下行数据：来源 IP */
  ip: string;
  /** 下行数据：来源端口 */
  port: string;
  /** 下行数据：认证方式 */
  method: string;
  /** 下行数据：是否成功 */
  success: boolean;
  /** 下行数据：会话PID */
  pid: string;
  /** 下行数据：原始日志行 */
  raw: string;
  /** 下行数据：日志来源 */
  source: string;
  /** 下行数据：主机名 */
  hostname: string;
  /** 下行数据：会话ID */
  session_id: string;
  /** 下行数据：终端 tty */
  tty: string;
}

export interface SSHLoginLogResult {
  /** 下行数据：日志列表 */
  list: SSHLoginRecord[];
  /** 下行数据：总数 */
  total: number;
  /** 下行数据：当前页码 */
  page: number;
  /** 下行数据：每页条数 */
  size: number;
  /** 下行数据：日志文件列表 */
  files: string[];
}

/** ~/.ssh 下的一份私钥档案 */
export interface SSHPrivateKey {
  /** 下行数据：文件名（不含目录） */
  name: string;
  /** 下行数据：算法类型 ssh-ed25519 / ssh-rsa 等 */
  type: string;
  /** 下行数据：SHA256 指纹 */
  fingerprint: string;
  /** 下行数据：描述（取自同名公钥的备注字段，创建时填写） */
  comment: string;
  /** 下行数据：私钥是否设置口令 */
  encrypted: boolean;
  /** 下行数据：是否存在同名 .pub 公钥文件 */
  has_pub: boolean;
  /** 下行数据：文件大小（字节） */
  size: number;
  /** 下行数据：最近修改时间（Unix 秒） */
  updated: number;
  /** 下行数据：目标环境中的绝对路径 */
  path: string;
}

export interface SSHPrivateKeyListResult {
  /** 下行数据：私钥列表 */
  list: SSHPrivateKey[];
  /** 下行数据：数量 */
  total: number;
  /** 下行数据：目标用户 */
  user: string;
  /** 下行数据：用户家目录 */
  home: string;
  /** 下行数据：执行环境 */
  environment: SSHEnvironment;
}

export interface SSHPrivateKeyCreateResult {
  /** 生成的密钥对（私钥内容仅在本次完整返回） */
  key: SSHGeneratedKey;
  /** 下行数据：落盘后的私钥档案 */
  item: SSHPrivateKey;
}

export interface SSHPrivateKeyDetailResult {
  /** 下行数据：私钥档案 */
  item: SSHPrivateKey;
  /** 下行数据：PEM 私钥内容 */
  private_key: string;
  /** 下行数据：同名 .pub 公钥内容（不存在时为空） */
  public_key: string;
}

/** SSH 守护状态（内置面板进程的功能模块，无独立 systemd 服务） */
export interface SSHGuardianStatus {
  /** 当前环境是否支持（需要 Linux / root / systemd） */
  available: boolean;
  /** 守护配置是否已初始化（config.toml 存在） */
  initialized: boolean;
  /** 监控循环是否运行中 */
  running: boolean;
  /** 是否已开启（面板重启后自动恢复监控） */
  enabled: boolean;
  /** 本次监控运行时长 */
  uptime: string;
  /** 检测间隔（秒） */
  interval: number;
  /** 守护配置文件（config.toml 绝对路径） */
  config_file: string;
  /** SSH 配置源目录（sshd_config 所在目录） */
  source: string;
  /** 配置备份目录（多版本备份） */
  backup_dir: string;
  /** SSH 监听端口 */
  port: number;
  /** 是否系统包安装（false = 编译安装） */
  default_install: boolean;
  /** 实际使用的 SSH 服务名（自定义优先，否则自动探测） */
  service: string;
  /** 自定义 SSH 服务名（空 = 自动探测） */
  custom_service: string;
  /** 自定义 SSH 配置源目录（空 = 自动探测） */
  custom_source_dir: string;
  /** 累计监控周期数 */
  check_count: number;
  /** 累计成功恢复次数（检出异常后本周期恢复正常） */
  recover_count: number;
  /** 最近检查时间 */
  last_check: string;
  /** 最近成功恢复时间（未发生过为空） */
  last_recover: string;
}

/** SSH 守护自定义配置校验结果（POST /ssh/guardian/validate） */
export interface SSHGuardianValidateResult {
  /** 是否全部通过 */
  valid: boolean;
  /** 未通过项的原因（逐条可读） */
  errors: string[];
  /** 归一化后的服务名 */
  service: string;
}

/** 宿主机 Web 终端一次性票据 */
export interface SSHHostTerminalTicket {
  /** 一次性连接票据（60 秒有效） */
  ticket: string;
  /** 票据过期时间（Unix 秒级时间戳） */
  expires_at: number;
}

/** 宿主机终端访问管控信息（GET /ssh/terminal_access） */
export interface SSHTerminalAccess {
  /** 当前客户端 IP */
  client_ip: string;
  /** 当前 IP 是否在白名单内 */
  allowed: boolean;
  /** 不在白名单时的提示 */
  reason?: string;
  /** 生效配置文件路径（白名单所在文件） */
  config_file: string;
  /** 当前白名单条目（shell 修改后重启生效） */
  allow_ips: string[];
  /** 已忽略条目（0.0.0.0 / :: 等任意来源写法，等价放行所有来源） */
  ignored_ips?: string[];
  /** 是否已配置白名单（false = 终端拒绝所有访问） */
  configured: boolean;
}
