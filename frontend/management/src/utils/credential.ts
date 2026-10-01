/**
 * 账号凭据校验规则（与后端 application/handler/setup/credential.go 保持同步）
 *
 * 设计取舍：**用户名宽松、密码严格**。
 *
 * - 用户名：只要求非空、无空格、长度合理、且不含危险符号。
 *   纯字母、纯数字、字母数字混排、`admin-01`、`admin.name` 等写法一律放行
 *   （不再沿用 webcore 的「仅字母/数字/下划线/汉字」规则，该规则会拒掉
 *   `admin.name` 这类常见用户名）。
 * - 密码：保留组合强度要求——长度 8~64，且至少包含
 *   「字母 / 数字 / 符号」中的两类。
 *
 * 两端的规则必须一致：任何一侧收紧都会让另一侧的提示与实际校验不符。
 */

/** 用户名最小长度 */
export const USERNAME_MIN_LEN = 1;
/** 用户名最大长度 */
export const USERNAME_MAX_LEN = 32;
/** 密码最小长度 */
export const PASSWORD_MIN_LEN = 8;
/** 密码最大长度 */
export const PASSWORD_MAX_LEN = 64;

/** 用户名允许的字符：字母、数字、下划线、短横线、点与 @ */
export const USERNAME_PATTERN = /^[A-Za-z0-9_.@-]+$/;

/** 校验用户名；通过返回 undefined，否则返回错误提示 */
export function validateUsername(value?: string): string | undefined {
  const username = (value ?? "").trim();
  if (username.length < USERNAME_MIN_LEN) return "请输入用户名";
  if (username.length > USERNAME_MAX_LEN)
    return `用户名不能超过 ${USERNAME_MAX_LEN} 个字符`;
  if (/\s/.test(username)) return "用户名不能包含空格";
  if (!USERNAME_PATTERN.test(username))
    return "用户名只能由字母、数字、下划线、短横线、点或 @ 组成";
  return undefined;
}

/** 统计密码覆盖的字符类别数（字母 / 数字 / 符号） */
export function passwordCategories(value: string): number {
  let categories = 0;
  if (/[A-Za-z]/.test(value)) categories += 1;
  if (/[0-9]/.test(value)) categories += 1;
  if (/[^A-Za-z0-9]/.test(value)) categories += 1;
  return categories;
}

/** 校验密码；通过返回 undefined，否则返回错误提示 */
export function validatePassword(value?: string): string | undefined {
  const password = value ?? "";
  if (password.length < PASSWORD_MIN_LEN)
    return `密码不能少于 ${PASSWORD_MIN_LEN} 个字符`;
  if (password.length > PASSWORD_MAX_LEN)
    return `密码不能超过 ${PASSWORD_MAX_LEN} 个字符`;
  if (passwordCategories(password) < 2)
    return "密码需包含字母、数字、符号中的至少两类";
  return undefined;
}
