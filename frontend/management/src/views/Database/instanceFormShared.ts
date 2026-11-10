/** 实例表单共享常量与工具（自 InstanceFormModal 拆分） */
import type { DatabaseType } from "@/types/database/response";

/** 数据库类型选项（新建实例 / 列表筛选共用） */
export const TYPE_OPTIONS: { value: DatabaseType; label: string }[] = [
  { value: "mysql", label: "MySQL" },
  { value: "mariadb", label: "MariaDB" },
  { value: "postgresql", label: "PostgreSQL" },
  { value: "redis", label: "Redis" },
  { value: "valkey", label: "Valkey" },
  { value: "mongodb", label: "MongoDB" },
];

/** 连接表单中随数据库类型变化的字段定义（与后端 model.FieldsOf 对齐） */
export interface ConnectionFieldSpec {
  /** 初始库 */
  initialDB: { visible: boolean; label: string; extra: string };
  /** 管理账号 */
  username: {
    visible: boolean;
    required: boolean;
    label: string;
    extra: string;
  };
  /** 管理密码 */
  password: { label: string; extra: string; requiredForRemote: boolean };
  /** TLS / 客户端证书 */
  tls: { visible: boolean };
}

/** SQL / MongoDB：账号必填，远程实例必须给密码，支持 TLS 与初始库 */
function sqlFields(initialDBExtra: string): ConnectionFieldSpec {
  return {
    initialDB: { visible: true, label: "初始库", extra: initialDBExtra },
    username: {
      visible: true,
      required: true,
      label: "管理账号",
      extra: "",
    },
    password: {
      label: "管理密码",
      extra: "宿主机/容器免密部署可留空",
      requiredForRemote: true,
    },
    tls: { visible: true },
  };
}

/** 缓存类（Redis / Valkey）：无账号、无初始库，密码即 requirepass 可为空 */
const CACHE_FIELDS: ConnectionFieldSpec = {
  initialDB: { visible: false, label: "初始库", extra: "" },
  username: { visible: false, required: false, label: "管理账号", extra: "" },
  password: {
    label: "访问密码（requirepass）",
    extra: "Redis / Valkey 无账号与初始库概念，免密部署可留空",
    requiredForRemote: false,
  },
  tls: { visible: false },
};

/** 各类型的字段定义；mariadb 归 SQL 组，valkey 归缓存组 */
const FIELD_SPECS: Record<DatabaseType, ConnectionFieldSpec> = {
  mysql: sqlFields("可空，连接测试不指定库"),
  mariadb: sqlFields("可空，连接测试不指定库"),
  postgresql: sqlFields("默认 postgres"),
  mongodb: sqlFields("默认 admin，同时作为认证库"),
  redis: CACHE_FIELDS,
  valkey: CACHE_FIELDS,
};

/** 未知类型的保守兜底（按 SQL 类处理，避免漏校验必填字段） */
const DEFAULT_FIELDS = sqlFields("可空");

/** 取类型的字段定义；未知类型按 SQL 类保守处理 */
export function fieldSpecOf(type?: string): ConnectionFieldSpec {
  const key = String(type ?? "")
    .trim()
    .toLowerCase() as DatabaseType;
  return FIELD_SPECS[key] ?? DEFAULT_FIELDS;
}

/** 缓存类（Redis / Valkey）：连接不需要管理账号 */
export function isCacheType(type?: string): boolean {
  return !fieldSpecOf(type).username.visible;
}

/** 缓存类不使用的字段：提交时剔除，避免类型切换后的残留值上行 */
const CACHE_UNUSED_FIELDS = [
  "initial_db",
  "username",
  "ssl",
  "skip_verify",
  "root_cert",
  "client_key",
  "client_cert",
];

/** 按字段定义裁剪表单值（隐藏字段不提交） */
export function connectionPayload<T extends object>(
  values: T,
  type?: string,
): T {
  if (!isCacheType(type)) return values;
  return Object.fromEntries(
    Object.entries(values).filter(
      ([key]) => !CACHE_UNUSED_FIELDS.includes(key),
    ),
  ) as unknown as T;
}

/** 区分「校验失败」（错误已标注在字段上）与接口异常 */
export function isValidateFailed(err: unknown): boolean {
  return Boolean((err as { errorFields?: unknown })?.errorFields);
}
