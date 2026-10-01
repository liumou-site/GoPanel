/**
 * 令牌与登录路径的本地存储
 *
 * 所有读写都包了 try/catch：浏览器隐私模式下 localStorage 可能直接抛错，
 * 这里吞掉异常回退空值，避免整个应用启动失败。
 */

/** 管理后台 token 的 localStorage 键名 */
export const TOKEN_NAME = "gopanel-admin-token";

/** ENTRY_KEY 安全入口登录路径的本地缓存（由 AuthContext 查询 /auth/entry 后写入） */
export const ENTRY_KEY = "gopanel-admin-login-path";

export function getToken(): string {
  try {
    return localStorage.getItem(TOKEN_NAME) || "";
  } catch {
    return "";
  }
}

export function setToken(token: string) {
  try {
    if (token) {
      localStorage.setItem(TOKEN_NAME, token);
    } else {
      localStorage.removeItem(TOKEN_NAME);
    }
  } catch {
    // ignore
  }
}

/** 读取当前登录页路径；未缓存时回退为 /login */
export function getLoginPath(): string {
  try {
    return localStorage.getItem(ENTRY_KEY) || "/login";
  } catch {
    return "/login";
  }
}

/** 写入当前登录页路径（安全入口状态变化时由 AuthContext 调用） */
export function setLoginPath(path: string) {
  try {
    if (path && path !== "/login") {
      localStorage.setItem(ENTRY_KEY, path);
    } else {
      localStorage.removeItem(ENTRY_KEY);
    }
  } catch {
    // ignore
  }
}
