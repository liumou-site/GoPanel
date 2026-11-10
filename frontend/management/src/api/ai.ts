/** AI 运维助手接口层：上下文、命令执行与流式对话。
 * 配置改为绑定「AI 平台账户」资产，相关接口见 @/api/aiAssets。 */

import { request } from "@/api/client";
import { postSSE } from "@/api/client/stream";
import type {
  AiChatRequest,
  AiExecuteCommandRequest,
  AiFileContextRequest,
} from "@/types/ai";
import type {
  AiExecResult,
  AiFileContextView,
  AiPanelContextView,
  AiStreamEvent,
} from "@/types/ai";

export function getAiPanelContext() {
  return request<AiPanelContextView>({
    url: "/ai/context/panel",
    method: "GET",
  });
}

export function getAiFileContext(data: AiFileContextRequest) {
  return request<AiFileContextView>({
    url: "/ai/context/file",
    method: "POST",
    data,
  });
}

/** 用户批准后的命令执行（后端再次校验审批凭证） */
export function executeAiCommand(data: AiExecuteCommandRequest) {
  return request<AiExecResult>({
    url: "/ai/commands/execute",
    method: "POST",
    data,
  });
}

/** 流式对话：SSE 事件由 stream.ts 统一解析 */
export function streamAiChat(
  data: AiChatRequest,
  onEvent: (event: AiStreamEvent) => void,
  signal?: AbortSignal,
) {
  return postSSE("/ai/chat", data, onEvent, signal);
}
