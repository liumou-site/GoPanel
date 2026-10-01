import { request } from "./client";
import type { ChangePasswordParams, LoginParams } from "@/types/auth/request";
import type {
  AuthEntryInfo,
  CaptchaInfo,
  LoginBgInfo,
  LoginResult,
  OAuthProvider,
  SM2KeyInfo,
  SafeEntryGuide,
  UserInfo,
} from "@/types/auth/response";

export function login(
  params: LoginParams,
  entrance?: string,
): Promise<LoginResult> {
  return request<LoginResult>({
    url: "/login",
    method: "POST",
    data: params,
    requestOptions: { withToken: false, paginated: false },
    // 安全入口启用时由 client.ts 拦截器统一携带 EntranceCode 头（base64，1Panel 线格式）；
    // 此处参数仅用于显式覆盖（拦截器优先取本地记忆/当前 URL 的入口段）
    headers: entrance ? { EntranceCode: btoa(entrance) } : undefined,
  });
}

export function logout(): Promise<void> {
  return request<void>({ url: "/logout", method: "POST" });
}

export function getCurrentUser(): Promise<UserInfo> {
  return request<UserInfo>({ url: "/user/info" });
}

/**
 * 修改当前用户密码
 * @param oldPassSM2 原密码 SM2 密文（hex）
 * @param newPassSM2 新密码 SM2 密文（hex）
 */
export function changePassword(
  oldPassSM2: string,
  newPassSM2: string,
): Promise<void> {
  return request<void>({
    url: "/user/password",
    method: "POST",
    data: {
      old_pass: oldPassSM2,
      new_pass: newPassSM2,
    } satisfies ChangePasswordParams,
  });
}

export function getCaptchaInfo(): Promise<CaptchaInfo> {
  return request<CaptchaInfo>({
    url: "/auth/captcha",
    method: "GET",
    requestOptions: { withToken: false, joinTime: false },
  });
}

export function getSM2Key(): Promise<SM2KeyInfo> {
  return request<SM2KeyInfo>({
    url: "/auth/sm2-key",
    method: "GET",
    requestOptions: { withToken: false },
  });
}

export function getAuthEntry(): Promise<AuthEntryInfo> {
  return request<AuthEntryInfo>({
    url: "/auth/entry",
    method: "GET",
    requestOptions: { withToken: false },
  });
}

export function getLoginBackground(): Promise<LoginBgInfo> {
  return request<LoginBgInfo>({
    url: "/auth/login-bg",
    method: "GET",
    requestOptions: { withToken: false },
  });
}

export function getOAuthProviders(): Promise<OAuthProvider[]> {
  return request<OAuthProvider[]>({
    url: "/auth/oauth_providers",
    method: "GET",
    requestOptions: { withToken: false },
  });
}

export function getSafeEntryGuide(): Promise<SafeEntryGuide> {
  return request<SafeEntryGuide>({
    url: "/auth/safe-entry-guide",
    method: "GET",
    requestOptions: { withToken: false, expect404: true, jsonResponse: true },
  });
}
