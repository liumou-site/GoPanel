/** 系统设置 — HTTPS：查看证书状态 / 切换证书源（自建 CA ↔ 自定义证书） */
import { request } from "@/api/client";

/** 一套证书的摘要 */
export interface TlsCertInfo {
  source: "self" | "custom";
  subject: string;
  issuer: string;
  sans: string[];
  not_before: number;
  not_after: number;
}

/** GET /manager/settings/tls 响应 */
export interface TlsState {
  enabled: boolean;
  source: "self" | "custom";
  self: TlsCertInfo | null;
  custom: TlsCertInfo | null;
  active: TlsCertInfo | null;
  hint: string;
}

/** POST /manager/settings/tls 上行 */
export interface TlsSaveParams {
  source: "self" | "custom";
  cert?: string;
  key?: string;
}

export function getTlsState() {
  return request<TlsState>({
    url: "/manager/settings/tls",
    method: "GET",
  });
}

export function saveTlsSource(data: TlsSaveParams) {
  return request<TlsState>({
    url: "/manager/settings/tls",
    method: "POST",
    data,
  });
}
