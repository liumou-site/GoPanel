/**
 * 随机口令生成（前端本地生成，不经网络）。
 *
 * 字符集可配置：JWT / 会话密钥等字段常要求「只允许字母数字」或「固定
 * 十六进制」，生成结果会流向编排文件 / .env / SQL / shell 参数；默认
 * alphanumeric 不含符号，避免转义与引号问题。
 */

/** 支持的随机字符集（与后端 password 参数的 charset 一致） */
export type SecretCharset =
  "alphanumeric" | "letters" | "digits" | "hex" | "base64";

/** 字符集及其中文名称（校验提示用） */
export const SECRET_CHARSETS: Record<
  SecretCharset,
  { chars: string; label: string }
> = {
  alphanumeric: {
    chars: "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ",
    label: "字母和数字",
  },
  letters: {
    chars: "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ",
    label: "英文字母",
  },
  digits: { chars: "0123456789", label: "数字" },
  hex: { chars: "0123456789abcdef", label: "十六进制字符（0-9a-f）" },
  base64: {
    chars: "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/",
    label: "Base64 字符",
  },
};

/** 默认长度（数据库相关字段的口径：8-64 位） */
export const SECRET_DEFAULT_LENGTH = 16;

/** 未声明 charset 时的默认生成字符集 */
export const SECRET_DEFAULT_CHARSET: SecretCharset = "alphanumeric";

/** 规范化字符集：未知值回退默认，避免模板写错导致生成空串 */
export function normalizeSecretCharset(charset?: string): SecretCharset {
  return charset && charset in SECRET_CHARSETS
    ? (charset as SecretCharset)
    : SECRET_DEFAULT_CHARSET;
}

/** 字符集校验正则（用于前端表单提示，与后端口径一致） */
export function secretCharsetPattern(charset: SecretCharset): RegExp {
  switch (charset) {
    case "letters":
      return /^[A-Za-z]+$/;
    case "digits":
      return /^[0-9]+$/;
    case "hex":
      return /^[0-9a-fA-F]+$/;
    case "base64":
      return /^[A-Za-z0-9+/]+={0,2}$/;
    default:
      return /^[A-Za-z0-9]+$/;
  }
}

/**
 * 生成随机口令（默认 16 位、字母数字）。
 *
 * 用 crypto.getRandomValues 取随机数，不使用 Math.random；
 * 长度为 0 或负数时返回空串。
 */
export function randomSecret(
  len: number = SECRET_DEFAULT_LENGTH,
  charset: string = SECRET_DEFAULT_CHARSET,
): string {
  if (len <= 0) {
    return "";
  }
  const chars = SECRET_CHARSETS[normalizeSecretCharset(charset)].chars;
  const buf = new Uint32Array(len);
  crypto.getRandomValues(buf);
  return Array.from(buf, (v) => chars[v % chars.length]).join("");
}
