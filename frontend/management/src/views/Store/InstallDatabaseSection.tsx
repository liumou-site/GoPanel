/**
 * 安装向导第 1 步的数据库关联区块：应用声明 [database] / [[databases]]
 * （app.toml）时渲染，支持一个应用同时关联多类实例（如堡垒机同时关联
 * PostgreSQL 与 Redis）。
 *
 * required=true：强制关联，「数据库管理」实例选择等字段始终展示；
 * required=false：先勾选「使用外部数据库」才展开关联字段，不勾选时
 * 应用使用自身内置存储（如 SQLite），不注入任何数据库变量。
 *
 * 复用安装表单实例（字段名 db_<组下标>_<字段>，如 db_0_instance_uuid），
 * 默认值由 databaseDefaults 统一给出：安装详情加载时预填，单组字段组件
 * 负责同步显示与应用配置变化的回填（见 InstallDatabaseGroupFields）。
 */
import type { FormInstance } from "antd";
import type { DatabaseOption } from "@/types/database/response";
import type { StoreAppDatabase } from "@/types/store/options";
import { randomSecret } from "@/utils/secret";
import DatabaseGroupFields from "./InstallDatabaseGroupFields";

/** 数据库关联字段的字段名（db_<组下标>_<字段>，提交时从动态参数中拆出） */
const DATABASE_FIELD_RE =
  /^db_(\d+)_(use_external|instance_uuid|name|username|password)$/;

/** 组内字段名（安装表单以 db_<下标>_<字段> 命名，多组并存互不冲突） */
export function dbFieldKey(index: number, field: string): string {
  return `db_${index}_${field}`;
}

/** 判断表单键是否为数据库关联字段（收集提交时与普通安装参数区分） */
export function isDatabaseFieldKey(key: string): boolean {
  return DATABASE_FIELD_RE.test(key);
}

/** 解析表单键的组下标与字段名（仅对数据库关联字段合法） */
export function parseDatabaseFieldKey(
  key: string,
): { index: number; field: string } | null {
  const matched = DATABASE_FIELD_RE.exec(key);
  if (!matched) {
    return null;
  }
  return { index: Number(matched[1]), field: matched[2] };
}

/** 生成随机数据库用户名：应用标识前缀（截断 8 位）+ 随机后缀，如 blog_a8f3k2 */
export function randomDBUsername(ident: string): string {
  const prefix =
    ident
      .toLowerCase()
      .replace(/[^a-z0-9]/g, "")
      .slice(0, 8) || "app";
  const suffix = randomSecret(6).toLowerCase();
  return `${prefix}_${suffix}`;
}

/** mariadb 与 mysql、valkey 与 redis 归同组兼容（与后端 NormalizeType 一致） */
export function databaseGroup(type: string): string {
  if (type === "mariadb") return "mysql";
  if (type === "valkey") return "redis";
  return type;
}

/** 按应用声明的 types 过滤可关联的实例（mariadb↔mysql、valkey↔redis 同组兼容） */
export function filterDatabaseInstances(
  types: string[],
  instances: DatabaseOption[],
): DatabaseOption[] {
  const groups = types.map(databaseGroup);
  return instances.filter((item) => groups.includes(databaseGroup(item.type)));
}

/** 默认库名兜底：与后端 storeSanitizeDBName 一致（连字符等转下划线） */
function sanitizeDBName(ident: string): string {
  return (
    ident
      .trim()
      .slice(0, 64)
      .replace(/[^a-zA-Z0-9_]/g, "_") || "app"
  );
}

/** 安装表单数据库关联字段的默认值 */
export interface DatabaseDefaults {
  /** 默认库名（应用声明优先，否则按应用标识合法化） */
  name: string;
  /** 默认账号（应用声明优先，否则随机生成） */
  username: string;
  /** 默认密码（面板生成的随机口令，仅字母数字） */
  password: string;
  /** 库名是否来自应用声明（用于表单提示） */
  nameFromApp: boolean;
  /** 账号是否来自应用声明（用于表单提示） */
  userFromApp: boolean;
}

/** 应用配置的默认数据库 / 账号信息：声明值优先，未声明由面板生成 */
export function databaseDefaults(
  database: StoreAppDatabase,
  ident: string,
): DatabaseDefaults {
  return {
    name: database.name || sanitizeDBName(ident),
    username: database.user || randomDBUsername(ident),
    password: randomSecret(16),
    nameFromApp: !!database.name,
    userFromApp: !!database.user,
  };
}

interface Props {
  /** 应用声明的数据库关联组列表（[[databases]]，按声明顺序渲染） */
  databases: StoreAppDatabase[];
  /** 由安装向导传入的表单实例（规范：窗体组件不自建 form） */
  form: FormInstance;
  /** 「数据库管理」全部实例下拉项 */
  instances: DatabaseOption[];
  /** 实例列表加载中 */
  loading: boolean;
  /** 应用 ident（默认库名回退） */
  ident: string;
}

export default function InstallDatabaseSection({
  databases,
  form,
  instances,
  loading,
  ident,
}: Props) {
  const multi = databases.length > 1;
  return (
    <>
      <div className="store-form-group">数据库</div>
      {databases.map((database, index) => (
        <DatabaseGroupFields
          key={index}
          index={index}
          multi={multi}
          database={database}
          form={form}
          instances={instances}
          loading={loading}
          ident={ident}
        />
      ))}
    </>
  );
}
