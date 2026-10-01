/** 认证相关的本地存储：token 与登录用户信息 */

import type { UserInfo } from "@/types/auth/response";

const USER_KEY = "gopanel-admin-user";

/** 登录用户信息的兜底值（未登录 / 解析失败） */
export const EMPTY_USER: UserInfo = {
  id: 0,
  username: "",
  name: "",
  roles: [],
};

export function readUserInfo(): UserInfo {
  try {
    const raw = localStorage.getItem(USER_KEY);
    if (raw) return JSON.parse(raw) as UserInfo;
  } catch {
    // ignore
  }
  return EMPTY_USER;
}

export function writeUserInfo(info: UserInfo) {
  try {
    localStorage.setItem(USER_KEY, JSON.stringify(info));
  } catch {
    // ignore
  }
}

export function clearUserInfo() {
  try {
    localStorage.removeItem(USER_KEY);
  } catch {
    // ignore
  }
}
