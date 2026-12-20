/**
 * 响应解包与错误信息组装
 *
 * 后端统一返回 `{ code, data, message, request_id? }` 信封，code === 200 解包 data。
 */

/** 从后端响应体提取可展示的错误文案（兼容 message/msg/error/detail 与纯文本）。 */
export function extractBackendMessage(data: unknown): string {
  if (typeof data === "string") return data.trim();
  if (!data || typeof data !== "object") return "";
  const obj = data as Record<string, unknown>;
  for (const key of ["message", "msg", "error", "detail"]) {
    const value = obj[key];
    if (typeof value === "string" && value.trim()) return value.trim();
  }
  return "";
}

/** 标准信封的解包结果 */
export interface StandardEnvelope {
  /** 是否标准信封 */
  matched: boolean;
  /** code === 200 */
  ok: boolean;
  /** 成功时为解包后的 data；失败时为错误文案 */
  payload: unknown;
}

/** 判定并解包 { code, data, message, request_id? } 信封 */
export function readStandardEnvelope(res: unknown): StandardEnvelope {
  if (!res || typeof res !== "object" || !("code" in res)) {
    return { matched: false, ok: false, payload: res };
  }
  const env = res as Record<string, unknown>;
  if (env.code === 200) {
    return {
      matched: true,
      ok: true,
      payload: env.data,
    };
  }
  return {
    matched: true,
    ok: false,
    payload: withRequestID(
      extractBackendMessage(env) || `code ${String(env.code)}`,
      typeof env.request_id === "string" ? env.request_id : undefined,
    ),
  };
}

/**
 * 将 request_id 附加到错误信息末尾。
 * 用户反馈问题时可按该 id 与后端结构化日志关联排查。
 */
export function withRequestID(message: string, requestID?: string): string {
  if (!requestID) return message;
  return `${message} (request_id: ${requestID})`;
}

/** 从 axios 错误对象读取服务端回传的请求 ID（axios 已把响应头键小写化） */
export function getServerRequestID(error: unknown): string {
  const headers = (
    error as { response?: { headers?: Record<string, unknown> } }
  )?.response?.headers;
  if (!headers) return "";
  const rid = headers["x-request-id"] ?? headers["X-Request-ID"];
  return Array.isArray(rid) ? String(rid[0] ?? "") : String(rid ?? "");
}

/** 生成客户端请求追踪 ID（16 字节随机 hex，服务端对已携带的 X-Request-ID 原样透传） */
export function generateRequestID(): string {
  try {
    const buf = new Uint8Array(16);
    crypto.getRandomValues(buf);
    return Array.from(buf)
      .map((b) => b.toString(16).padStart(2, "0"))
      .join("");
  } catch (err) {
    console.warn("[GoPanel] 生成请求 ID 失败，回退随机串", err);
    return Math.random().toString(36).slice(2) + Date.now().toString(36);
  }
}
