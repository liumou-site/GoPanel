import type {
  BastionAuthType,
  BastionExportFormat,
  BastionImportFormat,
  BastionImportGroupMode,
} from "./response";
/** 新增/编辑入参（凭据留空表示沿用原值） */
export interface BastionHostFormData {
  /** 上行参数：主机备注名 */
  name: string;
  /** 上行参数：主机地址（IP 或域名） */
  host: string;
  /** 上行参数：SSH 端口 */
  port: number;
  /** 上行参数：登录用户名 */
  username: string;
  /** 上行参数：认证方式 password=密码 / key=私钥 */
  auth_type: BastionAuthType;
  /** 是否记住（加密托管）登录凭据；false 时连接时手动输入，默认 true */
  remember_credential?: boolean;
  /** 上行参数：登录密码（留空表示沿用原值/不上传），可选 */
  password?: string;
  /** 上行参数：私钥内容，可选 */
  private_key?: string;
  /** 上行参数：私钥口令，可选 */
  passphrase?: string;
  /** 上行参数：所属分组 UUID，可选 */
  group_uuid?: string;
  /** 上行参数：备注，可选 */
  remark?: string;
  /** 上行参数：本机私钥文件名（从面板所在机器 ~/.ssh 读取），可选 */
  local_key_name?: string;
  /** 上行参数：读取本机私钥的目标用户（留空沿用登录用户），可选 */
  local_key_user?: string;
}

/** 表单连通性检测入参（保存前实测；编辑时携带 uuid 表示可回退托管凭据） */
export interface BastionHostFormCheckPayload extends BastionHostFormData {
  /** 上行参数：主机 UUID（编辑时携带），可选 */
  uuid?: string;
}

/** 发起连接时临时输入的凭据（主机未托管凭据时必填，不落库） */
export interface BastionConnectPayload {
  /** 登录用户名；留空沿用主机配置的用户名 */
  username?: string;
  /** 上行参数：临时登录密码，可选 */
  password?: string;
  /** 上行参数：临时私钥内容，可选 */
  private_key?: string;
  /** 上行参数：临时私钥口令，可选 */
  passphrase?: string;
}

/** 导入参数（凭据为「统一凭据」，清单文件本身不含密码/私钥） */
export interface BastionImportOptions {
  /** 上行参数：导入文件格式，可选 */
  format?: BastionImportFormat;
  /** 上行参数：分组归属策略，可选 */
  group_mode?: BastionImportGroupMode;
  /** 上行参数：导入后统一归入的分组 UUID，可选 */
  group_uuid?: string;
  /** 上行参数：统一登录用户名，可选 */
  username?: string;
  /** 上行参数：统一认证方式，可选（空串=自动） */
  auth_type?: BastionAuthType | "";
  /** 上行参数：统一登录密码，可选 */
  password?: string;
  /** 上行参数：统一私钥内容，可选 */
  private_key?: string;
  /** 上行参数：统一私钥口令，可选 */
  passphrase?: string;
  /** 上行参数：统一备注，可选 */
  remark?: string;
  /** 同名主机是否覆盖更新（默认跳过） */
  overwrite?: boolean;
}

/** 导出参数 */
export interface BastionExportOptions {
  /** 上行参数：导出格式，可选 */
  format?: BastionExportFormat;
  /** 与列表筛选一致：名称/地址/用户关键字 */
  keyword?: string;
  /** 上行参数：按分组筛选，可选 */
  group_uuid?: string;
  /** 上行参数：按状态筛选，可选 */
  status?: string;
  /** 是否导出密码明文（需安全码） */
  include_password?: boolean;
  /** 是否导出私钥明文（需安全码，结果打包为 zip） */
  include_private_key?: boolean;
  /** 是否导出私钥口令明文（需安全码） */
  include_passphrase?: boolean;
  /** 安全码（开启防护且导出凭据时必填） */
  security_code?: string;
}
