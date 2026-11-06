export interface SSHWhitelistEntry {
  /** 上行参数：允许登录的系统用户名 */
  user: string;
  /** 上行参数：允许来源地址，可选 */
  from?: string;
}

/** 创建私钥参数（POST /ssh/private-keys） */
export interface SSHCreatePrivateKeyParams {
  /** 上行参数：目标用户（默认 root） */
  user?: string;
  /** 私钥文件名，留空自动命名 id_<type> */
  name?: string;
  /** ed25519 / rsa / ecdsa，默认 ed25519 */
  type?: string;
  /** 上行参数：密钥位数（RSA 2048~8192、ECDSA 256/384/521） */
  bits?: number;
  /** 上行参数：公钥注释 */
  comment?: string;
  /** 上行参数：私钥口令（留空不加密；非空按 OpenSSH 加密格式落盘） */
  passphrase?: string;
  /** 创建后同步把公钥写入 authorized_keys */
  install_public_key?: boolean;
}

export interface SSHImportPrivateKeyParams {
  /** 上行参数：目标用户（默认 root） */
  user?: string;
  /** 私钥文件名（前端必填，留空自动命名 id_imported） */
  name?: string;
  /** 上行参数：私钥 PEM 文本（必填） */
  private_key: string;
  /** 上行参数：可选公钥文本（未提供且私钥未加密时自动派生） */
  public_key?: string;
  /** 上行参数：备注（写入派生公钥尾部） */
  comment?: string;
  /** 上行参数：可选私钥口令（记录到面板托管，供详情查看 / 复制） */
  passphrase?: string;
  /** 导入后同步把公钥写入 authorized_keys */
  install_public_key?: boolean;
}

/** SSH 守护参数（POST /ssh/guardian/enable|restart|validate） */
export interface SSHGuardianParams {
  /** 检测间隔（秒），留空取默认 180（校验接口忽略） */
  interval?: number;
  /** 自定义 SSH 服务名（systemd 单元名，留空 = 自动探测） */
  service?: string;
  /** 自定义 SSH 配置源目录（绝对路径，留空 = 自动探测） */
  source_dir?: string;
}

/** 设置宿主机终端安全码参数（POST /ssh/terminal_security） */
export interface SSHTerminalSecuritySetParams {
  /** 新安全码（4-64 位） */
  code: string;
  /** 旧安全码（已设置过安全码时必填） */
  old_code?: string;
}
