/** 数据库管理域类型 — 各数据库引擎的请求（MySQL / PostgreSQL / Redis / MongoDB） */

// ==================== MySQL ====================

export interface MysqlDBCreate {
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：字符集（如 utf8mb4） */
  format: string;
  /** 上行参数：排序规则（如 utf8mb4_general_ci） */
  collation?: string;
  /** 上行参数：同时创建的账号，可选 */
  username?: string;
  /** 上行参数：账号密码，可选 */
  password?: string;
  /** 上行参数：账号可访问主机（如 %），可选 */
  permission?: string;
  /** 上行参数：描述，可选 */
  description?: string;
}

export interface MysqlDBDelete {
  /** 上行参数：记录 UUID，可选 */
  uuid?: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface MysqlUserCreate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：密码 */
  password: string;
  /** 上行参数：授权主机（如 localhost / %） */
  host: string;
  /** 上行参数：描述，可选 */
  description?: string;
  /** 上行参数：初始授权的库列表，可选 */
  dbs?: string[];
}

export interface MysqlUserUpdate {
  /** 上行参数：被更新账号 UUID */
  user_uuid: string;
  /** 上行参数：新访问主机 */
  new_host: string;
  /** 上行参数：描述，可选 */
  description?: string;
}

export interface MysqlUserPassword {
  /** 上行参数：账号 UUID */
  user_uuid: string;
  /** 上行参数：新密码 */
  password: string;
}

export interface MysqlUserDelete {
  /** 上行参数：账号 UUID */
  user_uuid: string;
}

export interface MysqlGrantCreate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：授权访问的数据库名 */
  db: string;
  /** 上行参数：被授权账号 UUID */
  user_uuid: string;
}

export interface MysqlGrantDelete {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：解除授权的数据库名 */
  db: string;
  /** 上行参数：被授权账号 UUID */
  user_uuid: string;
}

export interface MysqlVariableItem {
  /** 上行参数：变量名 */
  param: string;
  /** 上行参数：变量值 */
  value: string;
}

export interface MysqlVariablesUpdate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：变量列表 */
  variables: MysqlVariableItem[];
}

// ==================== PostgreSQL ====================

export interface PostgresqlDBCreate {
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：编码（UTF8 等），可选 */
  format?: string;
  /** 上行参数：同时创建的账号，可选 */
  username?: string;
  /** 上行参数：账号密码，可选 */
  password?: string;
  /** 上行参数：是否超级用户，可选 */
  super_user?: boolean;
  /** 上行参数：描述，可选 */
  description?: string;
}

export interface PostgresqlDBDelete {
  /** 上行参数：记录 UUID，可选 */
  uuid?: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface PostgresqlPrivileges {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：数据库名，可选 */
  name?: string;
  /** 上行参数：被授权账号 UUID */
  user_uuid: string;
  /** 上行参数：是否超级用户 */
  super_user: boolean;
  /** 上行参数：描述，可选 */
  description?: string;
}

export interface PostgresqlUserCreate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：密码 */
  password: string;
  /** 上行参数：是否超级用户 */
  super_user?: boolean;
}

export interface PostgresqlUserPassword {
  /** 上行参数：账号 UUID */
  user_uuid: string;
  /** 上行参数：新密码 */
  password: string;
}

export interface PostgresqlUserDelete {
  /** 上行参数：账号 UUID */
  user_uuid: string;
}

// ==================== Redis ====================

export interface ChangeDBPassword {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：新密码 */
  value: string;
}

export interface RedisConfUpdate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：连接超时（秒），可选 */
  timeout?: string;
  /** 上行参数：最大客户端连接数，可选 */
  maxclients?: string;
  /** 上行参数：最大内存，可选 */
  maxmemory?: string;
}

export interface RedisPersistenceUpdate {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：持久化类型（aof/rdb），可选 */
  type?: string;
  /** 上行参数：是否开启 AOF（yes/no），可选 */
  appendonly?: string;
  /** 上行参数：AOF 刷盘策略（always/everysec/no），可选 */
  appendfsync?: string;
  /** 上行参数：RDB 快照规则（如 "900 1 300 10"），可选 */
  save?: string;
}

// ==================== MongoDB ====================

export interface MongodbDBCreate {
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：同时创建的账号，可选 */
  username?: string;
  /** 上行参数：账号密码，可选 */
  password?: string;
  /** 上行参数：权限（readWrite 等），可选 */
  permission?: string;
  /** 上行参数：描述，可选 */
  description?: string;
}

export interface MongodbDBDelete {
  /** 上行参数：记录 UUID，可选 */
  uuid?: string;
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface MongodbBind {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：被绑定账号 UUID */
  user_uuid: string;
}

export interface MongodbPassword {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：账号 UUID */
  user_uuid: string;
  /** 上行参数：新密码 */
  password: string;
}

export interface MongodbPrivileges {
  /** 上行参数：所属实例 UUID */
  instance_uuid: string;
  /** 上行参数：库名 */
  name: string;
  /** 上行参数：账号 UUID */
  user_uuid: string;
  /** 上行参数：权限（dbOwner/read/readWrite/userAdmin） */
  permission: string;
}
