/** 主机端口监控 API（监听端口 + 进程关联 + 防火墙放行状态） */

import { request } from "@/api/client";
import type {
  PortDetailResult,
  PortListResult,
  PortNetSpeedResult,
} from "@/types/port/response";

export function getPortList(
  params: {
    protocol?: string;
    keyword?: string;
    expose?: string;
    firewall?: string;
    user?: string;
  } = {},
) {
  return request<PortListResult>({
    url: "/port/list",
    method: "GET",
    params,
  });
}

export function getPortDetail(port: number, protocol?: string) {
  return request<PortDetailResult>({
    url: "/port/detail",
    method: "GET",
    params: protocol ? { port, protocol } : { port },
  });
}

export function getPortNetSpeed() {
  return request<PortNetSpeedResult>({
    url: "/port/net-speed",
    method: "GET",
  });
}
