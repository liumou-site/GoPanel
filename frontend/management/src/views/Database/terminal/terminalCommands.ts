/** 终端切换库命令生成（按 CLI 方言），以及数据库类型归一化。 */

export type NormalizedDBType = "mysql" | "postgresql" | "redis" | "mongodb";

/** 归一化类型：mariadb→mysql、valkey→redis，大小写/空格不敏感 */
export function normalizeDBType(type: string): NormalizedDBType {
  switch (
    String(type ?? "")
      .trim()
      .toLowerCase()
  ) {
    case "postgresql":
      return "postgresql";
    case "valkey":
    case "redis":
      return "redis";
    case "mongodb":
      return "mongodb";
    default:
      return "mysql";
  }
}

/** 库名白名单：杜绝以 - 开头被当成 CLI 选项或注入额外语句 */
const DB_NAME_RE = /^[A-Za-z0-9_$-]+$/;

/** 生成切库命令（含回车）；库名不合法返回空串，调用方不应注入 */
export function buildSwitchDatabaseCommand(
  type: string,
  database: string,
): string {
  const name = String(database ?? "").trim();
  if (!name) return "";
  switch (normalizeDBType(type)) {
    case "mysql":
      return DB_NAME_RE.test(name) ? `use \`${name}\`;\r` : "";
    case "postgresql":
      return DB_NAME_RE.test(name) ? `\\c ${name}\r` : "";
    case "mongodb":
      return DB_NAME_RE.test(name) ? `use ${name}\r` : "";
    case "redis":
      return /^\d+$/.test(name) ? `SELECT ${name}\r` : "";
    default:
      return "";
  }
}
