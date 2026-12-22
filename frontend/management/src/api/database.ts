/** 数据库管理 API — 实例与备份恢复 */

import { request } from "@/api/client";
import type {
  BackupCreate,
  BackupRecover,
  DatabaseCreate,
  DatabaseUpdate,
  DBCheck,
  DBQuickCommandCreate,
  DBQuickCommandUpdate,
} from "@/types/database/request";
import type {
  BackupFileView,
  ContainerInfo,
  DatabaseMonitor,
  DatabaseOption,
  DatabaseType,
  DatabaseView,
  DBQuickCommandView,
  DBTerminalProbe,
  DBTerminalSessionView,
  DBTerminalTicket,
  HostAdopt,
  HostServiceView,
  PagedData,
} from "@/types/database/response";

/** 分页查询实例 */
export function listDatabases(params: {
  keyword?: string;
  type?: string;
  from?: string;
  page?: number;
  size?: number;
}) {
  return request<PagedData<DatabaseView>>({
    url: "/manager/database/list",
    method: "GET",
    params,
  });
}

/** 实例下拉选项（按类型过滤可选） */
export function listDatabaseOptions(type?: DatabaseType) {
  return request<DatabaseOption[]>({
    url: "/manager/database/options",
    method: "GET",
    params: type ? { type } : undefined,
  });
}

/** 连接测试 */
export function checkDatabase(data: DBCheck) {
  return request<void>({
    url: "/manager/database/check",
    method: "POST",
    data,
    timeout: 30000,
  });
}

/** 新建实例 */
export function createDatabase(data: DatabaseCreate) {
  return request<DatabaseView>({
    url: "/manager/database",
    method: "POST",
    data,
  });
}

/** 更新实例 */
export function updateDatabase(data: DatabaseUpdate) {
  return request<DatabaseView>({
    url: `/manager/database/${data.uuid}`,
    method: "PUT",
    data,
  });
}

/** 删除实例（force 忽略关联检查） */
export function deleteDatabase(uuid: string, force = false) {
  return request<void>({
    url: `/manager/database/${uuid}`,
    method: "DELETE",
    params: force ? { force: "true" } : undefined,
  });
}

/** 本机容器探测 */
export function detectDatabaseContainers(type: DatabaseType) {
  return request<ContainerInfo[]>({
    url: "/manager/database/containers",
    method: "GET",
    params: { type },
  });
}

/** 同步实例内实际数据库到面板记录 */
export function syncDatabaseList(type: DatabaseType, instanceUuid: string) {
  return request<void>({
    url: `/manager/database/sync/${type}`,
    method: "POST",
    params: { instance_uuid: instanceUuid },
  });
}

/** 同步实例内实际用户到面板记录（补齐缺失的本地账号元数据） */
export function syncDatabaseUsers(type: DatabaseType, instanceUuid: string) {
  return request<void>({
    url: `/manager/database/sync_users/${type}`,
    method: "POST",
    params: { instance_uuid: instanceUuid },
  });
}

/** 数据库实例监控（按实例采集；不区分实例来源，指标随数据库类型变化） */
export function listDatabaseMonitor() {
  return request<DatabaseMonitor[]>({
    url: "/manager/database/monitor",
    method: "GET",
    timeout: 60000,
  });
}

/**
 * 指定节点的实例监控。
 *
 * 用于综合视图：URL 直接写全节点前缀，不经全局当前节点改写，
 * 这样一次请求可以并行取多台节点（与 api/proxy 的 *At 口径一致）。
 */
export function listDatabaseMonitorAt(nodeUuid: string) {
  return request<DatabaseMonitor[]>({
    url: nodeUuid
      ? `/node/${encodeURIComponent(nodeUuid)}/manager/database/monitor`
      : "/manager/database/monitor",
    method: "GET",
    timeout: 60000,
  });
}

/** 宿主机数据库服务探测（native + docker 两种形态） */
export function listHostServices() {
  return request<HostServiceView[]>({
    url: "/manager/database/host-services",
    method: "GET",
    timeout: 30000,
  });
}

/** 一键纳管宿主机数据库服务 */
export function adoptHostService(data: HostAdopt) {
  return request<DatabaseView>({
    url: "/manager/database/host-adopt",
    method: "POST",
    data,
    timeout: 30000,
  });
}

/** 对实例绑定的宿主机服务执行 systemd 操作 */
export function instanceServiceAction(
  uuid: string,
  action: "start" | "stop" | "restart" | "reload" | "enable" | "disable",
) {
  return request<{ unit: string; action: string }>({
    url: `/manager/database/${uuid}/service`,
    method: "POST",
    data: { action },
  });
}

// ==================== 备份恢复 ====================

export function listBackups(type: DatabaseType, database: string) {
  return request<BackupFileView[]>({
    url: "/manager/database/backups",
    method: "GET",
    params: { type, database },
  });
}

export function createBackup(data: BackupCreate) {
  return request<{ file_name: string }>({
    url: "/manager/database/backup",
    method: "POST",
    data,
    timeout: 600000,
  });
}

export function recoverDatabase(data: BackupRecover) {
  return request<void>({
    url: "/manager/database/recover",
    method: "POST",
    data,
    timeout: 600000,
  });
}

export function deleteBackup(
  type: DatabaseType,
  database: string,
  file_name: string,
) {
  return request<void>({
    url: "/manager/database/backup",
    method: "DELETE",
    params: { type, database, file_name },
  });
}

/** 实例终端可用性探测（能否打开终端、将使用哪个客户端） */
export function probeDatabaseTerminal(uuid: string) {
  return request<DBTerminalProbe>({
    url: `/manager/database/${encodeURIComponent(uuid)}/terminal/probe`,
    method: "GET",
  });
}

/** 签发实例终端一次性票据（凭面板已保存的凭据自动登录）。
 *  sessionId 非空时附着到既有终端会话，用于断线重连与输出回放。 */
export function createDatabaseTerminalTicket(uuid: string, sessionId?: string) {
  return request<DBTerminalTicket>({
    url: `/manager/database/${encodeURIComponent(uuid)}/terminal_ticket`,
    method: "POST",
    data: sessionId ? { session_id: sessionId } : {},
  });
}

// ==================== 终端增强：会话 / 库名 / 快捷命令 ====================

/** 在线终端会话列表（当前节点进程内） */
export function listTerminalSessions() {
  return request<DBTerminalSessionView[]>({
    url: "/manager/database/terminal/sessions",
    method: "GET",
  });
}

/** 强制关闭单个终端会话 */
export function closeTerminalSession(sid: string) {
  return request<void>({
    url: `/manager/database/terminal/sessions/${encodeURIComponent(sid)}/close`,
    method: "POST",
  });
}

/** 强制关闭全部终端会话 */
export function closeAllTerminalSessions() {
  return request<{ closed: number }>({
    url: "/manager/database/terminal/sessions/close_all",
    method: "POST",
  });
}

/** 直读实例内真实库名（终端切换库下拉） */
export async function listTerminalDatabases(uuid: string) {
  const res = await request<{ databases: string[] }>({
    url: `/manager/database/${encodeURIComponent(uuid)}/terminal/databases`,
    method: "GET",
    timeout: 30000,
  });
  return res.databases ?? [];
}

/** 快捷命令列表（内置预设 + 自定义） */
export function listQuickCommands(dbType?: string) {
  return request<DBQuickCommandView[]>({
    url: "/manager/database/terminal/commands",
    method: "GET",
    params: dbType ? { db_type: dbType } : undefined,
  });
}

/** 新增自定义快捷命令 */
export function createQuickCommand(data: DBQuickCommandCreate) {
  return request<DBQuickCommandView>({
    url: "/manager/database/terminal/commands",
    method: "POST",
    data,
  });
}

/** 修改自定义快捷命令 */
export function updateQuickCommand(uuid: string, data: DBQuickCommandUpdate) {
  return request<DBQuickCommandView>({
    url: `/manager/database/terminal/commands/${encodeURIComponent(uuid)}`,
    method: "PUT",
    data,
  });
}

/** 删除自定义快捷命令 */
export function deleteQuickCommand(uuid: string) {
  return request<void>({
    url: `/manager/database/terminal/commands/${encodeURIComponent(uuid)}`,
    method: "DELETE",
  });
}
