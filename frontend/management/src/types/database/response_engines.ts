/** 数据库管理域类型 — 各数据库引擎的响应（MySQL / PostgreSQL / Redis / MongoDB） */
import type { DatabaseFrom } from "./response";

// ==================== MySQL ====================

export interface MysqlDBView {
  /** 下行数据：主键 ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：创建时间（ISO 时间） */
  created_at: string;
  /** 下行数据：库名 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：所属实例 UUID */
  instance_uuid: string;
  /** 下行数据：字符集 */
  format: string;
  /** 下行数据：排序规则 */
  collation: string;
  /** 下行数据：绑定账号 UUID */
  user_uuid: string;
  /** 下行数据：可访问主机 */
  permission: string;
  /** 下行数据：已删除标记 */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间戳 */
  created: number;
}

export interface MysqlUserView {
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：用户名 */
  username: string;
  /** 下行数据：主机 */
  host: string;
  /** 下行数据：密码（仅新建/改密回显，列表为空） */
  password: string;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：已删除标记 */
  is_delete: boolean;
}

export interface MysqlGrantView {
  /** 下行数据：被授权库名 */
  db_name: string;
  /** 下行数据：被授权账号 UUID */
  user_uuid: string;
}

export interface MysqlGrantSummary {
  /** 下行数据：库名 */
  db_name: string;
  /** 下行数据：已授权账号 UUID 列表 */
  users: string[];
}

export interface MysqlStatus {
  /** 下行数据：运行时长（秒） */
  uptime: string;
  /** 下行数据：当前连接数 */
  threads_connected: string;
  /** 下行数据：历史最大连接数 */
  max_used_connections: string;
  /** 下行数据：累计请求数 */
  questions: string;
  /** 下行数据：累计接收字节 */
  bytes_received: string;
  /** 下行数据：累计发送字节 */
  bytes_sent: string;
  /** 下行数据：慢查询数 */
  slow_queries: string;
  /** 下行数据：InnoDB 缓冲池读取次数 */
  innodb_buffer_pool_reads: string;
  /** 下行数据：InnoDB 缓冲池命中请求 */
  innodb_buffer_pool_read_requests: string;
}

export interface MysqlVariables {
  /** 下行数据：最大连接数 */
  max_connections: string;
  /** 下行数据：InnoDB 缓冲池大小 */
  innodb_buffer_pool_size: string;
  /** 下行数据：慢查询日志开关 */
  slow_query_log: string;
  /** 下行数据：慢查询阈值（秒） */
  long_query_time: string;
  /** 下行数据：连接空闲超时 */
  wait_timeout: string;
  /** 下行数据：排序缓冲区大小 */
  sort_buffer_size: string;
  /** 下行数据：连接缓冲区大小 */
  join_buffer_size: string;
  /** 下行数据：读缓冲区大小 */
  read_buffer_size: string;
  /** 下行数据：线程缓存大小 */
  thread_cache_size: string;
  /** 下行数据：临时表大小 */
  tmp_table_size: string;
  /** 下行数据：键缓冲区大小 */
  key_buffer_size: string;
}

export interface FormatCollation {
  /** 下行数据：字符集 */
  format: string;
  /** 下行数据：该字符集可选的排序规则 */
  collations: string[];
}

// ==================== PostgreSQL ====================

export interface PostgresqlDBView {
  /** 下行数据：主键 ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：创建时间（ISO 时间） */
  created_at: string;
  /** 下行数据：库名 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：所属实例 UUID */
  instance_uuid: string;
  /** 下行数据：编码 */
  format: string;
  /** 下行数据：绑定账号 UUID */
  user_uuid: string;
  /** 下行数据：是否超级用户 */
  super_user: boolean;
  /** 下行数据：已删除标记 */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间戳 */
  created: number;
}

export interface PostgresqlUserView {
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：用户名 */
  username: string;
  /** 下行数据：是否超级用户 */
  super_user: boolean;
  /** 下行数据：描述 */
  description: string;
}

// ==================== Redis ====================

export interface RedisConfView {
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：端口 */
  port: number;
  /** 下行数据：容器名 */
  container_name: string;
  /** 下行数据：连接超时 */
  timeout: string;
  /** 下行数据：最大客户端数 */
  maxclients: string;
  /** 下行数据：密码开关（yes/no） */
  requirepass: string;
  /** 下行数据：最大内存 */
  maxmemory: string;
}

export interface RedisStatusView {
  /** 下行数据：端口 */
  tcp_port: string;
  /** 下行数据：运行天数 */
  uptime_in_days: string;
  /** 下行数据：当前连接客户端数 */
  connected_clients: string;
  /** 下行数据：已用内存 */
  used_memory: string;
  /** 下行数据：RSS 内存 */
  used_memory_rss: string;
  /** 下行数据：历史峰值内存 */
  used_memory_peak: string;
  /** 下行数据：内存碎片率 */
  mem_fragmentation_ratio: string;
  /** 下行数据：累计连接 */
  total_connections_received: string;
  /** 下行数据：累计命令 */
  total_commands_processed: string;
  /** 下行数据：每秒 OPS */
  instantaneous_ops_per_sec: string;
  /** 下行数据：键命中 */
  keyspace_hits: string;
  /** 下行数据：键未命中 */
  keyspace_misses: string;
}

export interface RedisPersistenceView {
  /** 下行数据：是否开启 AOF */
  appendonly: string;
  /** 下行数据：AOF 同步策略 */
  appendfsync: string;
  /** 下行数据：RDB 快照规则 */
  save: string;
}

// ==================== MongoDB ====================

export interface MongodbDBView {
  /** 下行数据：主键 ID */
  id: number;
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：创建时间（ISO 时间） */
  created_at: string;
  /** 下行数据：库名 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：所属实例 UUID */
  instance_uuid: string;
  /** 下行数据：绑定账号 UUID */
  user_uuid: string;
  /** 下行数据：已删除标记 */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间戳 */
  created: number;
}

export interface MongodbPrivilegesView {
  /** 下行数据：全局唯一标识（UUIDv7） */
  uuid: string;
  /** 下行数据：用户名 */
  username: string;
  /** 下行数据：权限 */
  permission: string;
}
