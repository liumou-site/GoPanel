/** 数据库管理域类型 — 请求（与后端 internal/model/database/Request*.go 对齐） */
import type { DatabaseFrom, DatabaseType } from "./response";

/** 创建实例 */
export interface DatabaseCreate {
  /** 上行参数：实例名称 */
  name: string;
  /** 上行参数：数据库类型（mysql / mariadb / postgresql / redis / valkey / mongodb） */
  type: DatabaseType;
  /** 上行参数：来源（local 容器 / host 宿主机安装 / remote 远程） */
  from: DatabaseFrom;
  /** 上行参数：版本，可选 */
  version?: string;
  /** 上行参数：连接地址（host） */
  address: string;
  /** 上行参数：容器所属引擎（local 来源；留空由后端按容器名探测） */
  engine?: string;
  /** 上行参数：容器引擎所属宿主用户 */
  engine_owner?: string;
  /** 上行参数：容器引擎端点（local 来源；同名容器跨引擎时精确路由） */
  engine_endpoint?: string;
  /** 上行参数：连接端口 */
  port: number;
  /** 上行参数：初始化数据库名，可选 */
  initial_db?: string;
  /** 上行参数：连接用户名（Redis / Valkey 无账号概念，不上行） */
  username?: string;
  /** 上行参数：连接密码（远程 SQL / MongoDB 必填，缓存类免密可为空） */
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
  /** 上行参数：实例 UUID */
  uuid: string;
  /** 上行参数：数据库类型 */
  type?: DatabaseType;
  /** 上行参数：版本 */
  version?: string;
  /** 上行参数：连接地址 */
  address?: string;
  /** 上行参数：容器所属引擎（local 来源） */
  engine?: string;
  /** 上行参数：容器引擎所属宿主用户 */
  engine_owner?: string;
  /** 上行参数：容器引擎端点（local 来源） */
  engine_endpoint?: string;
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
  /** 上行参数：连接用户名（Redis / Valkey 无账号概念，不上行） */
  username?: string;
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
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：备份文件名，可选（缺省按时间生成） */
  name?: string;
}

/** 恢复请求 */
export interface BackupRecover {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：备份名，可选 */
  name?: string;
  /** 上行参数：待恢复的备份文件名 */
  file_name: string;
}

/** 新增自定义快捷命令 */
export interface DBQuickCommandCreate {
  /** 上行参数：显示名称 */
  name: string;
  /** 上行参数：注入终端的命令文本 */
  command: string;
  /** 上行参数：适用数据库类型 */
  db_type: DatabaseType;
  /** 上行参数：排序值，可选 */
  sort?: number;
}

/** 修改自定义快捷命令（空字段沿用原值） */
export interface DBQuickCommandUpdate {
  /** 上行参数：显示名称，可选 */
  name?: string;
  /** 上行参数：命令文本，可选 */
  command?: string;
  /** 上行参数：适用数据库类型，可选 */
  db_type?: DatabaseType;
  /** 上行参数：排序值，可选 */
  sort?: number;
}
