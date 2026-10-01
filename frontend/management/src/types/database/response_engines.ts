/** 数据库管理域类型 — 各数据库引擎的响应（MySQL / PostgreSQL / Redis / MongoDB） */
import type { DatabaseFrom } from "./response";

// ==================== MySQL ====================

export interface MysqlDBView {
  /** 下行数据：记录 ID */
  id: number;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：MySQL 内的数据库名 */
  mysql_name: string;
  /** 下行数据：字符集 */
  format: string;
  /** 下行数据：排序规则 */
  collation: string;
  /** 下行数据：属主用户名 */
  username: string;
  /** 下行数据：用户权限 */
  permission: string;
  /** 下行数据：是否已被删除（软删除标记） */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

export interface MysqlUserView {
  /** 下行数据：用户名 */
  username: string;
  /** 下行数据：允许访问的主机 */
  host: string;
  /** 下行数据：密码占位（不回传明文） */
  password: string;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：是否已被删除（软删除标记） */
  is_delete: boolean;
}

export interface MysqlStatus {
  /** 下行数据：已运行时长 */
  uptime: string;
  /** 下行数据：当前连接线程数 */
  threads_connected: string;
  /** 下行数据：历史最大连接数 */
  max_used_connections: string;
  /** 下行数据：已处理请求数（Questions） */
  questions: string;
  /** 下行数据：累计接收字节 */
  bytes_received: string;
  /** 下行数据：累计发送字节 */
  bytes_sent: string;
  /** 下行数据：慢查询次数 */
  slow_queries: string;
  /** 下行数据：InnoDB 缓冲池磁盘读取次数 */
  innodb_buffer_pool_reads: string;
  /** 下行数据：InnoDB 缓冲池读请求次数 */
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
  /** 下行数据：空闲连接超时（秒） */
  wait_timeout: string;
  /** 下行数据：排序缓冲区大小 */
  sort_buffer_size: string;
  /** 下行数据：连接缓冲区大小 */
  join_buffer_size: string;
  /** 下行数据：顺序读缓冲区大小 */
  read_buffer_size: string;
  /** 下行数据：线程缓存大小 */
  thread_cache_size: string;
  /** 下行数据：临时表大小 */
  tmp_table_size: string;
  /** 下行数据：MyISAM 键缓冲区大小 */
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
  /** 下行数据：记录 ID */
  id: number;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：PostgreSQL 内的数据库名 */
  pg_name: string;
  /** 下行数据：模板/字符集 */
  format: string;
  /** 下行数据：属主用户名 */
  username: string;
  /** 下行数据：是否超级用户 */
  super_user: boolean;
  /** 下行数据：是否已被删除（软删除标记） */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}

export interface PostgresqlUserView {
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
  /** 下行数据：监听端口 */
  port: number;
  /** 下行数据：容器名 */
  container_name: string;
  /** 下行数据：客户端空闲超时（timeout） */
  timeout: string;
  /** 下行数据：最大连接数（maxclients） */
  maxclients: string;
  /** 下行数据：访问密码（requirepass） */
  requirepass: string;
  /** 下行数据：最大内存（maxmemory） */
  maxmemory: string;
}

export interface RedisStatusView {
  /** 下行数据：监听端口 */
  tcp_port: string;
  /** 下行数据：已运行天数 */
  uptime_in_days: string;
  /** 下行数据：当前连接客户端数 */
  connected_clients: string;
  /** 下行数据：已用内存 */
  used_memory: string;
  /** 下行数据：物理内存占用 */
  used_memory_rss: string;
  /** 下行数据：内存使用峰值 */
  used_memory_peak: string;
  /** 下行数据：内存碎片率 */
  mem_fragmentation_ratio: string;
  /** 下行数据：累计连接次数 */
  total_connections_received: string;
  /** 下行数据：累计执行命令数 */
  total_commands_processed: string;
  /** 下行数据：每秒 OPS */
  instantaneous_ops_per_sec: string;
  /** 下行数据：缓存命中次数 */
  keyspace_hits: string;
  /** 下行数据：缓存未命中次数 */
  keyspace_misses: string;
}

export interface RedisPersistenceView {
  /** 下行数据：AOF 开关（appendonly） */
  appendonly: string;
  /** 下行数据：AOF 刷盘策略（appendfsync） */
  appendfsync: string;
  /** 下行数据：RDB 保存策略（save） */
  save: string;
}

// ==================== MongoDB ====================

export interface MongodbDBView {
  /** 下行数据：记录 ID */
  id: number;
  /** 下行数据：实例名称 */
  name: string;
  /** 下行数据：来源（local / remote） */
  from: DatabaseFrom;
  /** 下行数据：MongoDB 内的数据库名 */
  mongo_name: string;
  /** 下行数据：用户名 */
  username: string;
  /** 下行数据：是否已被删除（软删除标记） */
  is_delete: boolean;
  /** 下行数据：描述 */
  description: string;
  /** 下行数据：创建时间（Unix 秒） */
  created: number;
}
