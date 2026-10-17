/** 认证上下文对外类型 */

import type { UserInfo } from "@/types/auth/response";

export interface AuthContextType {
  token: string; /** 当前登录令牌 */
  userInfo: UserInfo; /** 当前登录用户信息 */
  login: (
    /** 登录方法 */
    user: string,
    pass: string,
    captchaId?: string,
    captchaCode?: string,
  ) => Promise<boolean>;
  /** 验证码ID 在登录请求体中的字段名（取自 /auth/captcha 的 captchaIdent） */
  setCaptchaIdent: (ident: string) => void;
  logout: () => void; /** 退出登录并清除本地状态 */
  /** 安全入口是否启用 */
  safeEntryEnabled: boolean;
  /** 当前登录页路径（安全入口启用时为 /<随机路径>/login） */
  loginPath: string;
  /** 入口变更（管理页重置 / 开关）后同步登录页路径（缓存 + 状态） */
  updateLoginPath: (path: string) => void;
  /** 系统是否已完成初始化（管理员账号密码已设置） */
  installed: boolean;
  /** 入口状态是否已查询完成（未完成时不应渲染路由，避免登录页闪现） */
  entryReady: boolean;
  /** 未完成初始化时的引导页路径（完整时为 /setup） */
  setupPath: string;
  /** 重新查询入口状态（安装完成后刷新 installed / 安全入口状态） */
  refreshEntry: () => void;
  /** 已连接时的数据库类型（可安装的主数据库仅 mysql / sqlite） */
  dbType: string;
  /** 已连接时的库名（SQLite 为数据库文件路径） */
  dbDatabase: string;
  /** 后端不可达时的排查指引（可达时为空串） */
  backendHint: string;
}
