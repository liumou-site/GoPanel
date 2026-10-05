/** 实例表单共享常量与工具（自 InstanceFormModal 拆分） */

/** 数据库类型选项（新建实例选择用） */
export const TYPE_OPTIONS = [
  { value: "mysql", label: "MySQL" },
  { value: "mariadb", label: "MariaDB" },
  { value: "postgresql", label: "PostgreSQL" },
  { value: "redis", label: "Redis" },
  { value: "mongodb", label: "MongoDB" },
];

/** 区分「校验失败」（错误已标注在字段上）与接口异常 */
export function isValidateFailed(err: unknown): boolean {
  return Boolean((err as { errorFields?: unknown })?.errorFields);
}
