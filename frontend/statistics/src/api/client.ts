/**
 * 统计站请求客户端
 *
 * 统计端**没有登录态**：没有 Token、没有安全入口、没有节点前缀。
 * 与面板管理端的 client 相比，这里刻意只保留必要的三件事：
 *   - URL 前缀固定 /api；
 *   - 统一信封 {code, data, message} 解包（code === 200 取 data）；
 *   - GET 附加 _t 避免中间层缓存。
 */
import axios, { type AxiosRequestConfig } from "axios";

const apiClient = axios.create({
  baseURL: "/api",
  timeout: 15000,
  headers: { "Content-Type": "application/json" },
});

/** 统一信封 */
interface Envelope<T> {
  code: number;
  message?: string;
  data?: T;
}

/** 发起请求并解包 data（业务失败抛出后端文案） */
export async function request<T>(config: AxiosRequestConfig): Promise<T> {
  const isGet = (config.method || "GET").toUpperCase() === "GET";
  const res = await apiClient.request<Envelope<T>>({
    ...config,
    params: isGet ? { ...config.params, _t: Date.now() } : config.params,
  });
  const body = res.data;
  if (!body || typeof body !== "object" || typeof body.code !== "number") {
    return body as unknown as T;
  }
  if (body.code === 200) return body.data as T;
  throw new Error(body.message || `请求失败（code ${body.code}）`);
}
