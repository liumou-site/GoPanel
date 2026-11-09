/** AI 运维助手接口层：配置 CRUD、模型清单、测试连接、上下文、命令执行与流式对话 */

import { request } from "@/api/client";
import { postSSE } from "@/api/client/stream";
import type {
  AiChatRequest,
  AiDraft,
  AiExecuteCommandRequest,
  AiFileContextRequest,
  AiSaveConfigRequest,
} from "@/types/ai";
import type {
  AiConfigListView,
  AiConfigView,
  AiExecResult,
  AiFileContextView,
  AiModelsView,
  AiPanelContextView,
  AiStreamEvent,
  AiTestResult,
} from "@/types/ai";

/** 配置列表（脱敏）与服务商元信息 */
export function getAiConfigs() {
  return request<AiConfigListView>({ url: "/ai/config", method: "GET" });
}

export function addAiConfig(data: AiSaveConfigRequest) {
  return request<AiConfigView>({ url: "/ai/config", method: "POST", data });
}

export function editAiConfig(id: string, data: AiSaveConfigRequest) {
  return request<AiConfigView>({
    url: `/ai/config/${id}`,
    method: "PUT",
    data,
  });
}

export function deleteAiConfig(id: string) {
  return request<null>({ url: `/ai/config/${id}`, method: "DELETE" });
}

export function activateAiConfig(id: string) {
  return request<AiConfigListView>({
    url: `/ai/config/${id}/activate`,
    method: "PUT",
  });
}

/** 官方服务商返回官方清单；自定义地址返回 manual 模式空清单 */
export function getAiModels(draft: AiDraft) {
  return request<AiModelsView>({
    url: "/ai/models",
    method: "POST",
    data: draft,
  });
}

/** 弹窗「测试连接」 */
export function testAiConnection(draft: AiDraft) {
  return request<AiTestResult>({
    url: "/ai/test",
    method: "POST",
    data: draft,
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
