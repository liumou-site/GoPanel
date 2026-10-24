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

/** 证书资产摘要（证书管理同步，供选择器） */
export interface TlsAsset {
  uuid: string;
  name: string;
  domains: string[];
  source: string;
  not_after: number;
}

/** GET /manager/settings/tls 响应 */
export interface TlsState {
  enabled: boolean;
  source: "self" | "custom";
  self: TlsCertInfo | null;
  custom: TlsCertInfo | null;
  active: TlsCertInfo | null;
  /** 自定义证书绑定的资产 UUID（手动粘贴导入为空） */
  bound_asset: string;
  /** 可选择的证书资产列表 */
  assets: TlsAsset[];
  hint: string;
}

/** POST /manager/settings/tls 上行（asset_uuid 与 cert/key 二选一） */
export interface TlsSaveParams {
  source: "self" | "custom";
  asset_uuid?: string;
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
