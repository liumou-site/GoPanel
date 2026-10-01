/** 数据库管理域类型 — 各数据库引擎的请求（MySQL / PostgreSQL / Redis / MongoDB） */

// ==================== MySQL ====================

export interface MysqlDBCreate {
  /** 上行参数：实例 ID */
  name: string;
  /** 上行参数：新建数据库名 */
  database: string;
  /** 上行参数：字符集（如 utf8mb4） */
  format: string;
  /** 上行参数：排序规则（如 utf8mb4_general_ci） */
  collation?: string;
  /** 上行参数：同时创建的默认用户名，可选 */
  username?: string;
  /** 上行参数：默认用户密码，可选 */
  password?: string;
  /** 上行参数：默认用户权限（如 all） */
  permission?: string;
  /** 上行参数：描述 */
  description?: string;
}

export interface MysqlDBDelete {
  /** 上行参数：实例 ID */
  id?: number;
  /** 上行参数：实例 ID（同 id，兼容字段） */
  database: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface MysqlUserCreate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：新用户名 */
  username: string;
  /** 上行参数：用户密码 */
  password: string;
  /** 上行参数：允许访问的主机（如 localhost / %） */
  host: string;
  /** 上行参数：描述 */
  description?: string;
  /** 上行参数：授权的数据库名列表，可选 */
  dbs?: string[];
}

export interface MysqlUserUpdate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：待改用户名 */
  username: string;
  /** 上行参数：原访问主机 */
  host: string;
  /** 上行参数：新访问主机 */
  new_host: string;
  /** 上行参数：描述 */
  description?: string;
}

export interface MysqlUserPassword {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：访问主机 */
  host: string;
  /** 上行参数：新密码 */
  password: string;
}

export interface MysqlUserDelete {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：待删除用户名 */
  username: string;
  /** 上行参数：访问主机 */
  host: string;
}

export interface MysqlGrantCreate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：授权访问的数据库名 */
  db: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：访问主机 */
  host: string;
}

export interface MysqlGrantDelete {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：解除授权的数据库名 */
  db: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：访问主机 */
  host: string;
}

export interface MysqlVariableItem {
  /** 上行参数：变量名 */
  param: string;
  /** 上行参数：变量值 */
  value: string;
}

export interface MysqlVariablesUpdate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：待更新的变量列表 */
  variables: MysqlVariableItem[];
}

// ==================== PostgreSQL ====================

export interface PostgresqlDBCreate {
  /** 上行参数：实例 ID */
  name: string;
  /** 上行参数：新建数据库名 */
  database: string;
  /** 上行参数：模板/字符集，可选 */
  format?: string;
  /** 上行参数：同时创建的属主用户名，可选 */
  username?: string;
  /** 上行参数：属主用户密码，可选 */
  password?: string;
  /** 上行参数：是否授予超级用户权限 */
  super_user?: boolean;
  /** 上行参数：描述 */
  description?: string;
}

export interface PostgresqlDBDelete {
  /** 上行参数：实例 ID */
  id?: number;
  /** 上行参数：实例 ID（同 id，兼容字段） */
  database: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface PostgresqlPrivileges {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：数据库名，可选 */
  name?: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：是否授予超级用户权限 */
  super_user: boolean;
  /** 上行参数：描述 */
  description?: string;
}

// ==================== Redis ====================

export interface ChangeDBPassword {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：新密码 */
  value: string;
}

export interface RedisConfUpdate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：客户端空闲超时（timeout），可选 */
  timeout?: string;
  /** 上行参数：最大连接数（maxclients），可选 */
  maxclients?: string;
  /** 上行参数：最大内存（maxmemory），可选 */
  maxmemory?: string;
}

export interface RedisPersistenceUpdate {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：持久化模式（RDB/AOD 的 type），可选 */
  type?: string;
  /** 上行参数：AOF 开关（appendonly yes/no），可选 */
  appendonly?: string;
  /** 上行参数：AOF 刷盘策略（appendfsync），可选 */
  appendfsync?: string;
  /** 上行参数：RDB 保存策略（save 规则串），可选 */
  save?: string;
}

// ==================== MongoDB ====================

export interface MongodbDBCreate {
  /** 上行参数：实例 ID */
  name: string;
  /** 上行参数：新建数据库名 */
  database: string;
  /** 上行参数：管理员用户名 */
  username: string;
  /** 上行参数：管理员密码 */
  password: string;
  /** 上行参数：用户权限（如 readWrite） */
  permission?: string;
  /** 上行参数：描述 */
  description?: string;
}

export interface MongodbDBDelete {
  /** 上行参数：实例 ID */
  id?: number;
  /** 上行参数：实例 ID（同 id，兼容字段） */
  database: string;
  /** 上行参数：待删除的数据库名 */
  name: string;
  /** 上行参数：是否强制删除 */
  force_delete?: boolean;
}

export interface MongodbBind {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：数据库名 */
  name: string;
  /** 上行参数：绑定的用户名 */
  username: string;
  /** 上行参数：用户密码 */
  password: string;
}

export interface MongodbPassword {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：数据库名 */
  name: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：新密码 */
  password: string;
}

export interface MongodbPrivileges {
  /** 上行参数：实例 ID */
  database: string;
  /** 上行参数：数据库名 */
  name: string;
  /** 上行参数：用户名 */
  username: string;
  /** 上行参数：权限（如 readWrite） */
  permission: string;
}
