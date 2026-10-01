/**
 * 安装向导 API —— 管理员设置与安装进度
 *
 * 数据库连接与建表在启动阶段完成（config.toml / GOPANEL_DB_* 环境变量），
 * 向导只需「设置管理员」一步：
 *   - GET  /api/setup/state  查询安装状态（是否已有管理员账号）
 *   - POST /api/setup/admin  创建管理员账号，完成安装
 *   - GET  /api/progress     轮询安装进度（新后端即时完成，恒返回完成态）
 *
 * 所有路径均相对 /api（client.ts 的 baseURL），与后端 internal/handler/setup
 * 注册的 /api/setup/* 严格一致。
 */

import { request } from "./client";
import type { SetupAdminParams } from "@/types/setup/request";
import type { SetupProgress } from "@/types/setup/response";

/** 安装状态（GET /api/setup/state 的 data 段） */
export interface SetupState {
  /** 下行数据：是否已完成安装（管理员账号已创建） */
  installed: boolean;
}

/** 创建管理员账号的响应（data 段）：安装成功时若安全入口已启用，返回登录页路径与入口 token。 */
export interface SetupAdminResult {
  /** 固定为 ok */
  message: string;
  /** 安全入口启用时的登录页路径（如 /x7k2m9qd/login），未启用时为空串 */
  loginPath?: string;
  /**
   * 安全入口随机路径段（如 x7k2m9qd，即 EntranceCode 头的明文）。
   * 前端应写入登录路径本地记忆，使安装完成后的请求（如 /api/progress 轮询）
   * 自动携带 EntranceCode 头，避免「安装完成 → 入口生效 → 请求无入口被 401」。
   */
  entranceToken?: string;
}

/** 创建管理员账号（安装唯一一步，成功后系统即进入已安装状态）。 */
export function submitSetupAdmin(params: SetupAdminParams) {
  return request<SetupAdminResult>({
    url: "/setup/admin",
    method: "POST",
    data: params,
    requestOptions: { withToken: false },
  });
}

/** 查询安装状态（是否已有管理员账号）。 */
export function fetchSetupState(): Promise<SetupState> {
  return request<SetupState>({
    url: "/setup/state",
    method: "GET",
    requestOptions: { withToken: false },
  });
}

/** 轮询安装进度。 */
export function fetchSetupProgress(): Promise<SetupProgress> {
  return request<SetupProgress>({
    url: "/progress",
    method: "GET",
    requestOptions: { withToken: false, joinTime: true },
  });
}
