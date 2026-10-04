/** 数据库管理 API — PostgreSQL / Redis / MongoDB */

import { request } from "@/api/client";
import type {
  ChangeDBPassword,
  MongodbBind,
  MongodbDBDelete,
  MongodbDBCreate,
  MongodbPassword,
  MongodbPrivileges,
  MysqlUserDelete,
  MysqlUserPassword,
  PostgresqlDBDelete,
  PostgresqlDBCreate,
  PostgresqlPrivileges,
  RedisConfUpdate,
  RedisPersistenceUpdate,
} from "@/types/database/request_engines";
import type { PagedData } from "@/types/database/response";
import type {
  MongodbDBView,
  PostgresqlDBView,
  PostgresqlUserView,
  RedisConfView,
  RedisPersistenceView,
  RedisStatusView,
} from "@/types/database/response_engines";

// ==================== PostgreSQL ====================

export function listPgDBs(params: {
  instance_uuid: string;
  keyword?: string;
  page?: number;
  size?: number;
}) {
  return request<PagedData<PostgresqlDBView>>({
    url: "/manager/database/postgresql/dbs",
    method: "GET",
    params,
  });
}

export function createPgDB(data: PostgresqlDBCreate) {
  return request<void>({
    url: "/manager/database/postgresql/db",
    method: "POST",
    data,
  });
}

export function deletePgDB(data: PostgresqlDBDelete) {
  return request<void>({
    url: "/manager/database/postgresql/db/delete",
    method: "POST",
    data,
  });
}

export function listPgUsers(instanceUuid: string) {
  return request<PostgresqlUserView[]>({
    url: "/manager/database/postgresql/users",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function createPgUser(data: PostgresqlDBCreate) {
  return request<void>({
    url: "/manager/database/postgresql/user",
    method: "POST",
    data,
  });
}

export function changePgUserPassword(data: MysqlUserPassword) {
  return request<void>({
    url: "/manager/database/postgresql/user/password",
    method: "POST",
    data,
  });
}

export function deletePgUser(data: MysqlUserDelete) {
  return request<void>({
    url: "/manager/database/postgresql/user/delete",
    method: "POST",
    data,
  });
}

export function changePgPrivileges(data: PostgresqlPrivileges) {
  return request<void>({
    url: "/manager/database/postgresql/privileges",
    method: "POST",
    data,
  });
}

// ==================== Redis ====================

export function getRedisConf(instanceUuid: string) {
  return request<RedisConfView>({
    url: "/manager/database/redis/conf",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function updateRedisConf(data: RedisConfUpdate) {
  return request<void>({
    url: "/manager/database/redis/conf",
    method: "POST",
    data,
  });
}

export function getRedisStatus(instanceUuid: string) {
  return request<RedisStatusView>({
    url: "/manager/database/redis/status",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function changeRedisPassword(data: ChangeDBPassword) {
  return request<void>({
    url: "/manager/database/redis/password",
    method: "POST",
    data,
  });
}

export function getRedisPersistence(instanceUuid: string) {
  return request<RedisPersistenceView>({
    url: "/manager/database/redis/persistence",
    method: "GET",
    params: { instance_uuid: instanceUuid },
  });
}

export function updateRedisPersistence(data: RedisPersistenceUpdate) {
  return request<void>({
    url: "/manager/database/redis/persistence",
    method: "POST",
    data,
  });
}

// ==================== MongoDB ====================

export function listMongoDBs(params: {
  instance_uuid: string;
  keyword?: string;
  page?: number;
  size?: number;
}) {
  return request<PagedData<MongodbDBView>>({
    url: "/manager/database/mongodb/dbs",
    method: "GET",
    params,
  });
}

export function createMongoDB(data: MongodbDBCreate) {
  return request<void>({
    url: "/manager/database/mongodb/db",
    method: "POST",
    data,
  });
}

export function deleteMongoDB(data: MongodbDBDelete) {
  return request<void>({
    url: "/manager/database/mongodb/db/delete",
    method: "POST",
    data,
  });
}

export function bindMongoUser(data: MongodbBind) {
  return request<void>({
    url: "/manager/database/mongodb/bind",
    method: "POST",
    data,
  });
}

export function changeMongoPassword(data: MongodbPassword) {
  return request<void>({
    url: "/manager/database/mongodb/password",
    method: "POST",
    data,
  });
}

export function changeMongoPrivileges(data: MongodbPrivileges) {
  return request<void>({
    url: "/manager/database/mongodb/privileges",
    method: "POST",
    data,
  });
}

export function getMongoPrivileges(
  instanceUuid: string,
  name: string,
  userUuid: string,
) {
  return request<{ permission: string }>({
    url: "/manager/database/mongodb/privileges",
    method: "GET",
    params: { instance_uuid: instanceUuid, name, user_uuid: userUuid },
  });
}
