/**
 * axios 请求客户端
 *
 * 约定：
 * - 所有 URL 走 `/api` 前缀（开发环境经 Vite 代理）
 * - 自动携带 `Authorization: Bearer <token>`（localStorage: gopanel-admin-token）
 * - 安全入口启用时自动携带 `EntranceCode` 头（base64，1Panel 线格式），入口段取自
 *   本地记忆或当前 URL hash（后端中间件校验，不通过直接 401）
 * - GET 请求附加 `_t` 时间戳避免缓存
 * - 响应封装 { code, data, message, timestamp?, request_id? }，code === 200 时解包返回 data，否则抛错
 * - blob 响应（导出/下载）直接返回原始数据
 * - 401 时区分处理：登录页自身报错不跳转；节点反代链路（/node/<uuid>/...）的 401
 *   只回退当前节点、不注销会话；会话/令牌超时（被动注销）清除失效令牌后，
 *   安全入口启用时跳「安全入口拦截页」（#/error/safe-entry），未启用时回登录页
 * - 错误提示文案一律取自后端（或浏览器原始信息），控制台输出完整错误详情；
 *   后端返回 request_id 时会附加到错误信息中，便于与后端结构化日志关联排查
 * - 预期内的非 2xx 响应（expect404）：由调用方自行解析响应体，不触发全局 401 跳转与报错
 * - jsonResponse：显式要求后端返回 JSON（服务端按 X-Requested-With / Accept 内容协商）
 *
 * 实现按职责拆分于本目录：token 存储 / 安全入口解析 / 信封解包 / 拦截器 / 可达性探测，
 * 本文件只负责实例装配与对外 API，导入路径 `@/api/client` 保持不变。
 */
import axios, { type AxiosRequestConfig, type AxiosResponse } from "axios";
import { installInterceptors } from "./interceptors";

export {
  getToken,
  setToken,
  getLoginPath,
  setLoginPath,
  ENTRY_KEY,
  TOKEN_NAME,
} from "./token";
export {
  getEntranceSegment,
  isLoginRoute,
  isSafeEntryEnabled,
  setSafeEntryEnabledFlag,
} from "./entrance";
export { probeBackend, type BackendProbe } from "./probe";
export {
  ACTIVE_NODE_RESET_EVENT,
  ALL_NODES,
  getActiveNode,
  isAllNodes,
  setActiveNode,
  isNodeScopedURL,
  nodePrefixFor,
  nodeUUIDFromUrl,
  nodeScopedWsUrl,
  streamWsUrl,
  resetActiveNodeIfMatches,
  wsNodePrefix,
  type ActiveNode,
} from "./node";

declare module "axios" {
  export interface AxiosRequestConfig {
    requestOptions?: {
      withToken?: boolean;
      joinTime?: boolean;
      /** 允许 404 等预期内的状态码（由调用方解析响应体） */
      expect404?: boolean;
      /** 显式要求后端返回 JSON（附加 X-Requested-With 与 Accept） */
      jsonResponse?: boolean;
      /** 关闭自动分页参数归一化（默认开启） */
      paginated?: boolean;
    };
  }
}

/**
 * API 前缀：跟随 Vite 的 base 配置（默认 `/`）。
 * 自定义前缀部署（VITE_BASE=/admin/）时自动变为 `/admin/api`，
 * 与后端 `echo.SetPrefix` 部署形态保持一致，避免 API 全 404。
 */
const API_BASE = `${import.meta.env.BASE_URL || "/"}api`.replace(/\/+/g, "/");

const apiClient = axios.create({
  baseURL: API_BASE,
  // 默认等待 30s：后端查询类接口的采集超时就是 30s（如容器概览冷启动时
  // 等待一次采集完成），前端若先于后端放弃，用户只会看到「请求超时」，
  // 拿不到后端真正的原因。耗时更长的写操作在各自 API 里显式放宽。
  timeout: 30000,
  headers: {
    "Content-Type": "application/json",
    Accept: "application/json",
  },
});

installInterceptors(apiClient);

export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  return (await apiClient.request(config)) as T;
}

export async function requestBlob(config: AxiosRequestConfig): Promise<Blob> {
  const resp = await apiClient.request<never, AxiosResponse<Blob>>({
    ...config,
    responseType: "blob",
  });
  return resp.data;
}

/** Blob 响应 + 后端自定义响应头（用于区分导出内容来源等场景） */
export interface BlobResponse {
  blob: Blob;
  headers: Record<string, string>;
}

/**
 * 请求二进制内容并保留响应头。
 * 与 requestBlob 的差别：调用方需要读取后端响应头（如 X-GoPanel-Export-Source）时使用。
 */
export async function requestBlobWithHeaders(
  config: AxiosRequestConfig,
): Promise<BlobResponse> {
  const resp = await apiClient.request<never, AxiosResponse<Blob>>({
    ...config,
    responseType: "blob",
  });
  return { blob: resp.data, headers: normalizeHeaders(resp.headers) };
}

/** 归一化响应头为字符串字典（axios 头值可能是数组） */
function normalizeHeaders(raw: unknown): Record<string, string> {
  const out: Record<string, string> = {};
  if (!raw || typeof raw !== "object") return out;
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    if (value == null) continue;
    out[key.toLowerCase()] = Array.isArray(value)
      ? String(value[0])
      : String(value);
  }
  return out;
}

export default apiClient;
