/** dns-go 域名解析记录联动 API */

import { request } from "@/api/client";
import type { DNSRecordFormData } from "@/types/dns/request";
import type { DNSConfigInfo, DNSRecordListResult } from "@/types/dns/response";

export function getDNSList(params: {
  /** 上行参数：主机记录名筛选，可选 */
  host?: string;
  /** 上行参数：记录类型筛选，可选 */
  type?: string;
  /** 上行参数：页码，可选 */
  page?: number;
  /** 上行参数：每页条数，可选 */
  page_size?: number;
}) {
  return request<DNSRecordListResult>({
    url: "/manager/dns/records",
    method: "GET",
    params,
  });
}

export function addDNS(data: DNSRecordFormData) {
  return request<{ id: number }>({
    url: "/manager/dns/record_add",
    method: "POST",
    data,
  });
}

export function editDNS(id: number, data: DNSRecordFormData) {
  return request<void>({
    url: "/manager/dns/record_edit",
    method: "POST",
    params: { id },
    data,
  });
}

export function getDNSConfig() {
  return request<DNSConfigInfo>({
    url: "/manager/dns/config",
    method: "GET",
  });
}
