/**
 * SSH 守护（面板内置守护模块）类型
 *
 * 从 response.ts 拆出：守护状态结构体本身较大，且只被守护标签页使用。
 */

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
