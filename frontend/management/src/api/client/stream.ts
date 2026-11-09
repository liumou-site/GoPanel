/**
 * 流式请求通道（SSE over POST）
 *
 * 为什么不用 axios：全局实例 timeout 15s，会掐断长对话；且 SSE 需要逐块读取
 * ReadableStream。这里手动复刻 interceptors.ts 的鉴权 / 安全入口 / 追踪头，
 * 集中在这一处，禁止业务代码散落裸 fetch。
 */
import { getEntranceSegment } from "./entrance";
import { getToken } from "./token";
import { generateRequestID } from "./envelope";
import type { AiStreamEvent } from "@/types/ai";

const API_BASE = `${import.meta.env.BASE_URL || "/"}api`.replace(/\/+/g, "/");

/**
 * 发起一次 SSE 对话请求并逐事件回调。
 * 非 2xx 或返回 JSON 错误信封时抛出 Error（文案取后端 message）。
 */
export async function postSSE(
  path: string,
  body: unknown,
  onEvent: (event: AiStreamEvent) => void,
  signal?: AbortSignal,
): Promise<void> {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    Accept: "text/event-stream",
    "X-Request-ID": generateRequestID(),
  };
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  const entrance = getEntranceSegment();
  if (entrance) headers.EntranceCode = btoa(entrance);

  const response = await fetch(`${API_BASE}${path}`, {
    method: "POST",
    headers,
    body: JSON.stringify(body),
    signal,
  });
  if (!response.ok) {
    throw new Error(await errorMessage(response));
  }
  if (
    !response.body ||
    !response.headers.get("Content-Type")?.includes("text/event-stream")
  ) {
    throw new Error(await errorMessage(response));
  }
  await consumeStream(response.body, onEvent);
}

/** 逐块读取并按 SSE 空行分帧，解析 data: 后的 JSON 事件 */
async function consumeStream(
  body: ReadableStream<Uint8Array>,
  onEvent: (event: AiStreamEvent) => void,
): Promise<void> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    const frames = buffer.split("\n\n");
    buffer = frames.pop() ?? "";
    for (const frame of frames) {
      emitFrame(frame, onEvent);
    }
  }
  if (buffer.trim()) emitFrame(buffer, onEvent);
}

function emitFrame(frame: string, onEvent: (event: AiStreamEvent) => void) {
  const line = frame.split("\n").find((item) => item.startsWith("data:"));
  if (!line) return;
  const raw = line.slice(5).trim();
  if (!raw || raw === "[DONE]") return;
  try {
    onEvent(JSON.parse(raw) as AiStreamEvent);
  } catch (err) {
    console.error("[GoPanel] AI 流事件解析失败", err, raw);
  }
}

/** 从 JSON 错误信封里提取后端 message，失败时回退状态码文案 */
async function errorMessage(response: Response): Promise<string> {
  try {
    const text = await response.text();
    const parsed = JSON.parse(text) as { message?: string };
    return parsed.message || `请求失败（HTTP ${response.status}）`;
  } catch {
    return `请求失败（HTTP ${response.status}）`;
  }
}
