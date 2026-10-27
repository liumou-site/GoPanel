/** 数据库管理 API — 实例与备份恢复 */

import { request } from "@/api/client";
import type {
  BackupCreate,
  BackupRecover,
  DatabaseCreate,
  DatabaseUpdate,
  DBCheck,
} from "@/types/database/request";
import type {
  BackupFileView,
  ContainerInfo,
  DatabaseOption,
  DatabaseType,
  DatabaseView,
  DBTerminalProbe,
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

/** 签发实例终端一次性票据（凭面板已保存的凭据自动登录） */
export function createDatabaseTerminalTicket(uuid: string) {
  return request<DBTerminalTicket>({
    url: `/manager/database/${encodeURIComponent(uuid)}/terminal_ticket`,
    method: "POST",
  });
}
