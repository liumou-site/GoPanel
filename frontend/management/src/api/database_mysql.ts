/** 数据库管理 API — MySQL/MariaDB 库、账号、状态与参数 */

import { request } from "@/api/client";
import type {
  MysqlDBCreate,
  MysqlDBDelete,
  MysqlGrantCreate,
  MysqlGrantDelete,
  MysqlUserCreate,
  MysqlUserDelete,
  MysqlUserPassword,
  MysqlUserUpdate,
  MysqlVariablesUpdate,
} from "@/types/database/request_engines";
import type { PagedData } from "@/types/database/response";
import type {
  FormatCollation,
  MysqlDBView,
  MysqlStatus,
  MysqlUserView,
  MysqlVariables,
} from "@/types/database/response_engines";

export function listMysqlDBs(params: {
  instance_uuid: string;
  keyword?: string;
  page?: number;
  size?: number;
}) {
  return request<PagedData<MysqlDBView>>({
    url: "/manager/database/mysql/dbs",
    method: "GET",
    params,
  });
}

export function createMysqlDB(data: MysqlDBCreate) {
  return request<void>({
    url: "/manager/database/mysql/db",
    method: "POST",
    data,
  });
}

export function deleteMysqlDB(data: MysqlDBDelete) {
  return request<void>({
    url: "/manager/database/mysql/db/delete",
    method: "POST",
    data,
  });
}

export function listMysqlUsers(instanceUuid: string) {
  return request<MysqlUserView[]>({
    url: "/manager/database/mysql/users",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function createMysqlUser(data: MysqlUserCreate) {
  return request<void>({
    url: "/manager/database/mysql/user",
    method: "POST",
    data,
  });
}

export function updateMysqlUser(data: MysqlUserUpdate) {
  return request<void>({
    url: "/manager/database/mysql/user/update",
    method: "POST",
    data,
  });
}

export function changeMysqlUserPassword(data: MysqlUserPassword) {
  return request<void>({
    url: "/manager/database/mysql/user/password",
    method: "POST",
    data,
  });
}

export function deleteMysqlUser(data: MysqlUserDelete) {
  return request<void>({
    url: "/manager/database/mysql/user/delete",
    method: "POST",
    data,
  });
}

export function grantMysqlUser(data: MysqlGrantCreate) {
  return request<void>({
    url: "/manager/database/mysql/grant",
    method: "POST",
    data,
  });
}

export function revokeMysqlGrant(data: MysqlGrantDelete) {
  return request<void>({
    url: "/manager/database/mysql/grant/delete",
    method: "POST",
    data,
  });
}

export function getMysqlStatus(instanceUuid: string) {
  return request<MysqlStatus>({
    url: "/manager/database/mysql/status",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function getMysqlVariables(instanceUuid: string) {
  return request<MysqlVariables>({
    url: "/manager/database/mysql/variables",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function updateMysqlVariables(data: MysqlVariablesUpdate) {
  return request<void>({
    url: "/manager/database/mysql/variables",
    method: "POST",
    data,
  });
}

export function getMysqlFormats(instanceUuid: string) {
  return request<FormatCollation[]>({
    url: "/manager/database/mysql/formats",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function getMysqlRemoteAccess(instanceUuid: string) {
  return request<{ enabled: boolean }>({
    url: "/manager/database/mysql/remote-access",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}
