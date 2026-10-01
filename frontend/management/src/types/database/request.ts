/** 数据库管理域类型 — 请求（与后端 internal/model/database/Request*.go 对齐） */
import type { DatabaseFrom, DatabaseType } from "./response";

/** 创建实例 */
export interface DatabaseCreate {
  /** 上行参数：实例名称 */
  name: string;
  /** 上行参数：数据库类型（mysql / postgresql / redis / mongodb） */
  type: DatabaseType;
  /** 上行参数：来源（local 容器 / host 宿主机安装 / remote 远程） */
  from: DatabaseFrom;
  /** 上行参数：版本，可选 */
  version?: string;
  /** 上行参数：连接地址（host） */
  address: string;
  /** 上行参数：连接端口 */
  port: number;
  /** 上行参数：初始化数据库名，可选 */
  initial_db?: string;
  /** 上行参数：连接用户名 */
  username: string;
  /** 上行参数：连接密码 */
  password: string;
  /** 上行参数：绑定的宿主机 systemd unit（host 来源，可空） */
  service_unit?: string;
  /** 上行参数：是否启用 SSL */
  ssl?: boolean;
  /** 上行参数：CA 根证书（PEM，SSL 校验用） */
  root_cert?: string;
  /** 上行参数：客户端私钥（双向认证用） */
  client_key?: string;
  /** 上行参数：客户端证书（双向认证用） */
  client_cert?: string;
  /** 上行参数：是否跳过证书校验 */
  skip_verify?: boolean;
  /** 上行参数：连接超时（秒），可选 */
  timeout?: number;
  /** 上行参数：描述 */
  description?: string;
}

/** 更新实例（密码/证书留空沿用原值） */
export interface DatabaseUpdate {
  /** 上行参数：实例 ID */
  id: number;
  /** 上行参数：数据库类型 */
  type?: DatabaseType;
  /** 上行参数：版本 */
  version?: string;
  /** 上行参数：连接地址 */
  address?: string;
  /** 上行参数：连接端口 */
  port?: number;
  /** 上行参数：初始化数据库名 */
  initial_db?: string;
  /** 上行参数：连接用户名 */
  username?: string;
  /** 上行参数：连接密码（留空沿用原值） */
  password?: string;
  /** 上行参数：是否启用 SSL */
  ssl?: boolean;
  /** 上行参数：CA 根证书（留空沿用原值） */
  root_cert?: string;
  /** 上行参数：客户端私钥（留空沿用原值） */
  client_key?: string;
  /** 上行参数：客户端证书（留空沿用原值） */
  client_cert?: string;
  /** 上行参数：是否跳过证书校验 */
  skip_verify?: boolean;
  /** 上行参数：连接超时（秒） */
  timeout?: number;
  /** 上行参数：描述 */
  description?: string;
}

/** 连接测试 */
export interface DBCheck {
  /** 上行参数：数据库类型 */
  type: DatabaseType;
  /** 上行参数：连接地址 */
  address: string;
  /** 上行参数：连接端口 */
  port: number;
  /** 上行参数：初始数据库，可选 */
  initial_db?: string;
  /** 上行参数：连接用户名 */
  username: string;
  /** 上行参数：连接密码 */
  password: string;
  /** 上行参数：是否启用 SSL */
  ssl?: boolean;
  /** 上行参数：CA 根证书 */
  root_cert?: string;
  /** 上行参数：客户端私钥 */
  client_key?: string;
  /** 上行参数：客户端证书 */
  client_cert?: string;
  /** 上行参数：是否跳过证书校验 */
  skip_verify?: boolean;
  /** 上行参数：连接超时（秒） */
  timeout?: number;
}

/** 备份请求 */
export interface BackupCreate {
  /** 上行参数：数据库实例 ID */
  database: string;
  /** 上行参数：备份文件名，可选（缺省按时间生成） */
  name?: string;
}

/** 恢复请求 */
export interface BackupRecover {
  /** 上行参数：数据库实例 ID */
  database: string;
  /** 上行参数：备份名，可选 */
  name?: string;
  /** 上行参数：待恢复的备份文件名 */
  file_name: string;
}

export * from "./request_engines";
