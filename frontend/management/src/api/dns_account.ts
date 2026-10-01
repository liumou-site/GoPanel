/** 云平台 DNS 账号（厂商凭据托管）API，对应后端 /dnsaccount REST 路由 */

import { request } from "@/api/client";
import type { DNSAccountFormData } from "@/types/dns/account/request";
import type {
  CertProviderItem,
  DNSAccountItem,
  DNSAccountListResult,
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
