/**
 * 登录请求体。
 *
 * 验证码ID 的键名不是固定的：后端 `/auth/captcha` 会下发 `captchaIdent`
 * （本项目为 `captchaId`），校验时按该字段名读取（见后端
 * `captchabiz.VerifyCaptcha(ctx, "backend", "code", "captchaId")`）。
 * 因此这里用索引签名允许动态键名，由调用方按 `captchaIdent` 原样回传，
 * 避免后端换字段名后前端写死 `captchaId` 导致 `Missing captchaId`。
 */
export interface LoginParams {
  /** 上行参数：登录用户名 */
  user: string;
  /** 上行参数：登录密码（SM2 加密后的 hex 密文，非明文） */
  pass: string;
  /** 上行参数：用户输入的验证码，可选 */
  code?: string;
  /** 上行参数：是否记住登录，可选（由后端约定取值） */
  remember?: string;
  /** 上行参数：登录成功后跳转路径，可选 */
  next?: string;
  /** 验证码ID：键名取自 /auth/captcha 下发的 captchaIdent（默认 captchaId） */
  [captchaIdent: string]: string | undefined;
}

/**
 * 修改密码请求体。
 *
 * old_pass / new_pass 均为 SM2 加密后的密码密文（hex），
 * 加密契约与登录一致（utils/sm2.encryptPassword）。
 */
export interface ChangePasswordParams {
  /** 上行参数：原密码（SM2 加密后的 hex 密文） */
  old_pass: string;
  /** 上行参数：新密码（SM2 加密后的 hex 密文） */
  new_pass: string;
}
