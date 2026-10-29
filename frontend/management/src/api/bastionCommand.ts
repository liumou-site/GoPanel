/**
 * 堡垒机命令管控 / 水印 / 命令审计 API
 *
 * 对应后端路由：
 * - 敏感命令：GET/POST /bastion/command-rules，PUT/DELETE /bastion/command-rules/:id，
 *             POST /bastion/command-rules/:id/toggle
 * - 命令审计：GET /bastion/command-audits，GET /bastion/sessions/:id/commands
 * - 终端水印：GET/PUT /bastion/watermark
 *
 * 口径：审计为主、拦截为辅 —— 所有命令行都会留痕，命中规则的才被吃掉。
 */

import { request } from "@/api/client";
import type { ListResult } from "@/types/common";
import type {
  BastionCommandHit,
  BastionCommandRule,
  BastionWatermark,
  BastionWatermarkInput,
} from "@/types/bastion/response";

/** 敏感命令规则列表（含预置项） */
export function getCommandRules() {
  return request<{ list: BastionCommandRule[] }>({
    url: "/bastion/command-rules",
    method: "GET",
  });
}

/** 新增或修改规则：id 为 0 / 缺省时新增 */
export function saveCommandRule(rule: {
  /** 上行参数：规则ID（0 表示新增） */
  id?: number;
  /** 上行参数：命令或正则 */
  cmd: string;
  /** 上行参数：匹配方式 */
  match: "contains" | "regex";
  /** 上行参数：备注 */
  remark: string;
  /** 上行参数：是否启用 */
  enable: boolean;
}) {
  return request<BastionCommandRule>({
    url: rule.id
      ? `/bastion/command-rules/${rule.id}`
      : "/bastion/command-rules",
    method: rule.id ? "PUT" : "POST",
    data: rule,
  });
}

/** 删除规则（系统预置项会被拒绝） */
export function deleteCommandRule(id: number) {
  return request<{ deleted: boolean }>({
    url: `/bastion/command-rules/${id}`,
    method: "DELETE",
  });
}

/** 启用 / 禁用规则（下一次建立会话生效） */
export function toggleCommandRule(id: number, enable: boolean) {
  return request<{ enable: boolean }>({
    url: `/bastion/command-rules/${id}/toggle`,
    method: "POST",
    data: { enable },
  });
}

/** 历史命令审计（分页） */
export function getCommandAudits(params: {
  /** 上行参数：会话号 */
  session_id?: string;
  /** 上行参数：操作者 */
  username?: string;
  /** 上行参数：主机 UUID */
  host_uuid?: string;
  /** 上行参数：命令关键字 */
  keyword?: string;
  /** 上行参数：仅看拦截 */
  blocked?: boolean;
  /** 上行参数：起始时间（Unix 秒） */
  from?: number;
  /** 上行参数：结束时间（Unix 秒） */
  to?: number;
  /** 上行参数：页码 */
  page?: number;
  /** 上行参数：每页条数 */
  size?: number;
}) {
  return request<ListResult<BastionCommandHit>>({
    url: "/bastion/command-audits",
    method: "GET",
    params,
  });
}

/** 某次会话的命令流水 */
export function getSessionCommands(sessionId: string) {
  return request<{ list: BastionCommandHit[] }>({
    url: `/bastion/sessions/${sessionId}/commands`,
    method: "GET",
  });
}

/** 读取终端水印设置 */
export function getWatermark() {
  return request<BastionWatermark>({
    url: "/bastion/watermark",
    method: "GET",
  });
}

/** 保存终端水印设置 */
export function saveWatermark(data: BastionWatermarkInput) {
  return request<BastionWatermark>({
    url: "/bastion/watermark",
    method: "PUT",
    data,
  });
}
