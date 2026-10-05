/** DNS 解析记录 API（数据源 / 记录只读查询 / 域名列表 / dns-go 联动配置） */

import { request } from "@/api/client";
import type {
  DNSConfigInfo,
  DNSRecordPage,
  DNSRecordSource,
} from "@/types/dns/response";

/** 解析记录数据源列表（含状态与异常原因；仅 ok=true 的源可查询） */
export function getDNSSources() {
  return request<{ list: DNSRecordSource[] }>({
    url: "/manager/dns/sources",
    method: "GET",
  });
}

/** 解析记录只读列表（source 缺省为 dnsgo；account 源需同时传 account + domain） */
export function getDNSList(params: {
  source?: "dnsgo" | "account";
  /** DNS 账号 UUID（source=account 时必填） */
  account?: string;
  /** 域名（source=account 时必填） */
  domain?: string;
  host?: string;
  type?: string;
  page?: number;
  page_size?: number;
}) {
  return request<DNSRecordPage>({
    url: "/manager/dns/records",
    method: "GET",
    params,
  });
}

/** 云平台账号下的域名列表（账号源查询记录前选择） */
export function getDNSRecordDomains(account: string) {
  return request<{ domains: string[] }>({
    url: "/manager/dns/record-domains",
    method: "GET",
    params: { account },
  });
}

/** dns-go 联动配置概览 */
export function getDNSConfig() {
  return request<DNSConfigInfo>({
    url: "/manager/dns/config",
    method: "GET",
  });
}
