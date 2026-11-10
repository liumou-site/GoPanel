/** AI 运维助手接口层：上下文、命令执行与流式对话。
 * 配置改为绑定「AI 平台账户」资产，相关接口见 @/api/aiAssets。 */

import { request } from "@/api/client";
import { postSSE } from "@/api/client/stream";
import type {
  AiChatRequest,
  AiExecuteCommandRequest,
  AiFileContextRequest,
  AiToolSettings,
  AiToolSettingsRequest,
} from "@/types/ai";
import type {
  AiExecResult,
  AiFileContextView,
  AiPanelContextView,
  AiStreamEvent,
} from "@/types/ai";

/** 数据工具权限视图（含 MCP 接入地址） */
export function getAiToolSettings() {
  return request<AiToolSettings>({
    url: "/ai/tools/settings",
    method: "GET",
  });
}

/** 更新数据工具权限开关 */
export function saveAiToolSettings(data: AiToolSettingsRequest) {
  return request<AiToolSettings>({
    url: "/ai/tools/settings",
    method: "PUT",
    data,
  });
}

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
