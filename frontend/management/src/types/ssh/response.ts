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
  /** 下行数据：可选值列表（受全局登录方式限制） */
  options: {
    value: string;
    label: string;
    disabled?: boolean;
    reason?: string;
  }[];
  /** 下行数据：当前全局登录方式 */
  global_mode: SSHLoginMode;
  /** 下行数据：全局登录方式展示名 */
  global_label: string;
  /** 下行数据：全局方式是否显式配置 */
  global_explicit: boolean;
  /** 下行数据：root 档位是否与全局方式冲突 */
  inconsistent: boolean;
}

/** 全局 SSH 登录方式 */
export type SSHLoginMode = "password" | "key-only";

/** 全局登录方式选项 */
export interface SSHLoginModeOption {
  /** 下行数据：方式取值 */
  value: SSHLoginMode;
  /** 下行数据：展示名 */
  label: string;
  /** 下行数据：说明 */
  description: string;
}

/** 全局登录方式信息 */
export interface SSHLoginModeInfo {
  /** 下行数据：当前方式 */
  mode: SSHLoginMode;
  /** 下行数据：当前方式展示名 */
  label: string;
  /** 下行数据：是否显式配置 */
  explicit: boolean;
  /** 下行数据：是否允许密码认证 */
  password: boolean;
  /** 下行数据：是否允许公钥认证 */
  public_key: boolean;
  /** 下行数据：配置文件路径 */
  config: string;
  /** 下行数据：可选方式列表 */
  options: SSHLoginModeOption[];
  /** 下行数据：当前 root 档位 */
  root: "no" | "prohibit-password" | "yes";
  /** 下行数据：当前 root 档位展示名 */
  root_label: string;
  /** 下行数据：root 档位是否与全局方式冲突 */
  inconsistent: boolean;
}

/** 设置全局登录方式结果 */
export interface SSHLoginModeResult {
  /** 下行数据：修改前备份路径 */
  backup: string;
  /** 下行数据：生效方式 */
  value: SSHLoginMode;
  /** 下行数据：生效方式展示名 */
  label: string;
  /** 下行数据：是否需要重载 SSH */
  need_rs: boolean;
  /** 下行数据：是否同步调整了 root 档位 */
  root_adjusted: boolean;
  /** 下行数据：调整后的 root 档位 */
  root_value: string;
  /** 下行数据：调整后的 root 档位展示名 */
  root_label: string;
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
  /** 下行数据：托管的私钥口令（未托管时为空） */
  passphrase: string;
  /** 下行数据：口令是否已在面板托管（可复制） */
  passphrase_saved: boolean;
}
