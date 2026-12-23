/** AI 助手 · 响应实体与统一 SSE 事件类型 */
import type { AiProvider } from "./request";

/** 服务商元信息（官方地址固定，model_mode 决定模型选择控件） */
export interface AiProviderInfo {
  id: AiProvider;
  name: string;
  base_url: string;
  model_mode: "select" | "manual";
}

/** 配置脱敏视图（永不含 API Key 明文或密文） */
export interface AiConfigView {
  id: string;
  name: string;
  provider: AiProvider;
  base_url: string;
  model: string;
  key_mask: string;
  has_key: boolean;
  updated_at: number;
}

export interface AiConfigListView {
  list: AiConfigView[];
  active_id: string;
  providers: AiProviderInfo[];
}

/** 官方返回真实清单（select），自定义为 manual + 空清单 */
export interface AiModelsView {
  models: string[];
  mode: "select" | "manual";
  /** 前端请求异常时附带的本地错误文案（后端成功响应不含此字段） */
  error?: string;
}

/** 弹窗测试连接结果 */
export interface AiTestResult {
  ok: boolean;
  latency_ms: number;
  model_count: number;
  model_available: boolean;
  message: string;
}

export interface AiPanelContextView {
  summary: string;
  lines: string[];
}

export interface AiFileContextView {
  path: string;
  content: string;
  truncated: boolean;
}

/** 服务端签发的命令建议（approval_id 短 TTL、一次性、绑定用户与命令原文） */
export interface AiCommandSuggestion {
  approval_id: string;
  cmd: string;
  cwd: string;
  reason: string;
  risk: "low" | "medium" | "high";
}

/** 命令受控执行结果 */
export interface AiExecResult {
  ok: boolean;
  output: string;
  exit_code: number;
  cost_ms: number;
  blocked: boolean;
  message: string;
}

export interface AiUsage {
  prompt_tokens: number;
  completion_tokens: number;
  total_tokens: number;
}

/** 数据工具权限视图（与后端 ToolSettingsView 对齐） */
export interface AiToolSettings {
  db_query_enabled: boolean;
  api_query_enabled: boolean;
  logs_view_enabled: boolean;
  direct_action_enabled: boolean;
  mcp_manage_enabled: boolean;
  mcp_endpoint: string;
}

/** 数据工具权限更新请求（字段缺省表示保持原值） */
export interface AiToolSettingsRequest {
  db_query_enabled?: boolean;
  api_query_enabled?: boolean;
  logs_view_enabled?: boolean;
  direct_action_enabled?: boolean;
  mcp_manage_enabled?: boolean;
}

/** 后端重新封装后的统一 SSE 事件，前端只认这一套格式 */
export type AiStreamEvent =
  | { type: "delta"; text: string }
  | { type: "tool"; tool?: string; text?: string }
  | { type: "commands"; commands: AiCommandSuggestion[] }
  | {
      type: "exec";
      approval_id: string;
      cmd: string;
      result: AiExecResult;
    }
  | { type: "done"; usage?: AiUsage }
  | { type: "error"; message: string };
