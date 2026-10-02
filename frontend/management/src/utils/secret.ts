/**
 * 随机口令生成（前端本地生成，不经网络）。
 *
 * 字符集固定为「字母 + 数字」，不含符号：生成结果会流向多处，
 * 包括编排文件 / .env / SQL 语句 / shell 参数（数据库密码、商店应用
 * 密码等），含符号时容易踩转义与引号的坑；字母数字在
 * MySQL / PostgreSQL / MongoDB / Redis 与商店应用里都能直接用。
 */

/** 随机口令字符集（62 个字符，无符号） */
const SECRET_CHARS =
  "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ";

/** 默认长度（数据库相关字段的口径：8-64 位） */
export const SECRET_DEFAULT_LENGTH = 16;

/**
 * 生成随机口令（默认 16 位）。
 *
 * 用 crypto.getRandomValues 取随机数，不使用 Math.random；
 * 长度为 0 或负数时返回空串。
 */
export function randomSecret(len: number = SECRET_DEFAULT_LENGTH): string {
  if (len <= 0) {
    return "";
  }
  const buf = new Uint32Array(len);
  crypto.getRandomValues(buf);
  return Array.from(buf, (v) => SECRET_CHARS[v % SECRET_CHARS.length]).join("");
}
