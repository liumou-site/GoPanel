/** 云平台 DNS 账号（厂商凭据托管）API，对应后端 /dnsaccount REST 路由 */

import { request } from "@/api/client";
import type { DNSAccountFormData } from "@/types/dns/account/request";
import type {
  CertProviderItem,
  DNSAccountItem,
  DNSAccountListResult,
  DNSAccountTestResult,
  DNSProviderItem,
} from "@/types/dns/account/response";

export function getDNSAccountList(params: {
  /** 名称/厂商关键字 */
  keyword?: string;
  /** 厂商 */
  provider?: string;
  /** 启用状态：on / off */
  enabled?: string;
  page?: number;
  size?: number;
}) {
  return request<DNSAccountListResult>({
    url: "/dnsaccount",
    method: "GET",
    params,
  });
}

export function getDNSProviders() {
  return request<{
    list: DNSProviderItem[];
    total: number;
    cert_providers: CertProviderItem[];
  }>({
    url: "/dnsaccount/providers",
    method: "GET",
  });
}

export function addDNSAccount(data: DNSAccountFormData) {
  return request<DNSAccountItem>({
    url: "/dnsaccount",
    method: "POST",
    data,
  });
}

export function editDNSAccount(id: number, data: DNSAccountFormData) {
  return request<DNSAccountItem>({
    url: `/dnsaccount/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteDNSAccount(id: number) {
  return request<void>({
    url: `/dnsaccount/${id}`,
    method: "DELETE",
  });
}

export function testDNSAccount(data: {
  /** 上行参数：已保存账号 ID，可选（编辑时传入，凭据留空沿用原值） */
  id?: number;
  /** 上行参数：DNS 服务商标识 */
  provider?: string;
  /** 上行参数：AccessKey，可选（留空沿用已保存的值） */
  access_key?: string;
  /** 上行参数：AccessSecret，可选（留空沿用已保存的值） */
  access_secret?: string;
  /** 上行参数：API Token，可选（留空沿用已保存的值） */
  api_token?: string;
  /** 上行参数：地域，可选（留空沿用已保存的值） */
  region?: string;
}) {
  return request<DNSAccountTestResult>({
    url: "/dnsaccount/test",
    method: "POST",
    data,
  });
}
