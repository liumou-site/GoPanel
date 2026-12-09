/**
 * AI 会话共享类型与本地持久化工具（从 useAiAssistant 拆出，遵守单文件行数约束）。
 * 只持久化纯文本消息：审批凭证是短 TTL 内存态，刷新后不可复用。
 */
import type {
  AiChatMessage,
  AiCommandSuggestion,
  AiContextItem,
  AiExecResult,
} from "@/types/ai";

const STORAGE_KEY = "gopanel-ai-assistant-messages";
const AUTO_CONTEXT_KEY = "gopanel-ai-auto-context";
const MAX_SAVED_MESSAGES = 40;

export type AiCommandStatus =
  "pending" | "running" | "success" | "blocked" | "failed" | "ignored";

export interface AiCommandState {
  suggestion: AiCommandSuggestion;
  status: AiCommandStatus;
  result?: AiExecResult;
}

export interface AiMessage {
  id: string;
  role: "user" | "assistant";
  content: string;
  streaming?: boolean;
  commands: AiCommandState[];
}

export interface AiAssistantState {
  messages: AiMessage[];
  sending: boolean;
  contexts: AiContextItem[];
  /** 是否自动附带面板只读概览（默认开启，用户可在上下文栏关闭） */
  autoContext: boolean;
  pendingCount: number;
  send: (text: string) => Promise<void>;
  stop: () => void;
  clear: () => void;
  addContext: (item: AiContextItem) => void;
  removeContext: (index: number) => void;
  setAutoContext: (enabled: boolean) => void;
  approve: (approvalId: string) => Promise<void>;
  ignore: (approvalId: string) => void;
}

/** 自动附带面板概览的开关偏好（默认开启；隐私模式读不到时按开启处理）。 */
export function loadAutoContext(): boolean {
  try {
    return localStorage.getItem(AUTO_CONTEXT_KEY) !== "0";
  } catch {
    return true;
  }
}

export function saveAutoContext(enabled: boolean): void {
  try {
    localStorage.setItem(AUTO_CONTEXT_KEY, enabled ? "1" : "0");
  } catch {
    // 隐私模式下 localStorage 不可写，不影响当前会话
  }
}

export function newId(): string {
  return `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`;
}

export function loadMessages(): AiMessage[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    if (!raw) return [];
    const parsed = JSON.parse(raw) as AiChatMessage[];
    if (!Array.isArray(parsed)) return [];
    return parsed
      .filter(
        (item) => item && (item.role === "user" || item.role === "assistant"),
      )
      .map((item) => ({
        id: newId(),
        role: item.role,
        content: String(item.content || ""),
        commands: [],
      }));
  } catch {
    return [];
  }
}

/** 把某条命令的状态写回消息列表；未持有该命令的消息保持原对象引用（配合 memo）。 */
export function applyCommandStatus(
  messages: AiMessage[],
  approvalId: string,
  status: AiCommandStatus,
  result?: AiExecResult,
): AiMessage[] {
  return messages.map((item) => {
    const matched = item.commands.some(
      (cmd) => cmd.suggestion.approval_id === approvalId,
    );
    if (!matched) return item;
    return {
      ...item,
      commands: item.commands.map((cmd) =>
        cmd.suggestion.approval_id === approvalId
          ? { ...cmd, status, result: result ?? cmd.result }
          : cmd,
      ),
    };
  });
}

export function saveMessages(messages: AiMessage[]): void {
  try {
    const plain = messages
      .filter((item) => item.content.trim())
      .slice(-MAX_SAVED_MESSAGES)
      .map((item) => ({ role: item.role, content: item.content }));
    localStorage.setItem(STORAGE_KEY, JSON.stringify(plain));
  } catch {
    // 隐私模式下 localStorage 不可写，不影响当前会话
  }
}
