/**
 * AI 会话状态：消息流、SSE 事件消费、上下文附加、命令审批流程与本地会话保留。
 *
 * 命令绝不自动执行：只有用户点「批准执行」后才会携带服务端签发的 approval_id
 * 调用执行接口，后端还会再校验一次凭证、命令原文与危险规则。
 */
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { message } from "antd";
import { executeAiCommand, streamAiChat } from "@/api/ai";
import type {
  AiChatMessage,
  AiContextItem,
  AiExecResult,
  AiStreamEvent,
} from "@/types/ai";
import { reportError } from "@/utils/error";
import {
  loadMessages,
  newId,
  saveMessages,
  type AiAssistantState,
  type AiCommandStatus,
  type AiMessage,
} from "./aiSession";

export type {
  AiAssistantState,
  AiCommandState,
  AiCommandStatus,
  AiMessage,
} from "./aiSession";

export function useAiAssistant(activeId?: string): AiAssistantState {
  const [messages, setMessages] = useState<AiMessage[]>(loadMessages);
  const [sending, setSending] = useState(false);
  const [contexts, setContexts] = useState<AiContextItem[]>([]);
  const messagesRef = useRef(messages);
  const contextsRef = useRef(contexts);
  const abortRef = useRef<AbortController | null>(null);
  const sendingRef = useRef(false);

  messagesRef.current = messages;
  contextsRef.current = contexts;

  useEffect(() => {
    saveMessages(messages);
  }, [messages]);

  const appendText = useCallback((id: string, text: string) => {
    setMessages((prev) =>
      prev.map((item) =>
        item.id === id ? { ...item, content: item.content + text } : item,
      ),
    );
  }, []);

  const setCommandStatus = useCallback(
    (id: string, status: AiCommandStatus, result?: AiExecResult) => {
      setMessages((prev) =>
        prev.map((item) => ({
          ...item,
          commands: item.commands.map((cmd) =>
            cmd.suggestion.approval_id === id
              ? { ...cmd, status, result: result ?? cmd.result }
              : cmd,
          ),
        })),
      );
    },
    [],
  );

  const handleEvent = useCallback(
    (event: AiStreamEvent, assistantId: string) => {
      if (event.type === "delta") {
        appendText(assistantId, event.text);
        return;
      }
      if (event.type === "commands") {
        setMessages((prev) =>
          prev.map((item) =>
            item.id === assistantId
              ? {
                  ...item,
                  commands: [
                    ...item.commands,
                    ...event.commands.map((suggestion) => ({
                      suggestion,
                      status: "pending" as const,
                    })),
                  ],
                }
              : item,
          ),
        );
        return;
      }
      if (event.type === "error") {
        appendText(assistantId, `\n\n> ${event.message}`);
        message.error(event.message);
        return;
      }
      setMessages((prev) =>
        prev.map((item) =>
          item.id === assistantId ? { ...item, streaming: false } : item,
        ),
      );
    },
    [appendText],
  );

  const send = useCallback(
    async (text: string) => {
      const content = text.trim();
      if (!content || sendingRef.current) return;
      const userMessage: AiMessage = {
        id: newId(),
        role: "user",
        content,
        commands: [],
      };
      const assistantId = newId();
      const assistantMessage: AiMessage = {
        id: assistantId,
        role: "assistant",
        content: "",
        streaming: true,
        commands: [],
      };
      const history: AiChatMessage[] = messagesRef.current
        .filter((item) => item.content.trim())
        .map((item) => ({ role: item.role, content: item.content }));
      history.push({ role: "user", content });
      setMessages([...messagesRef.current, userMessage, assistantMessage]);
      sendingRef.current = true;
      setSending(true);
      const controller = new AbortController();
      abortRef.current = controller;
      try {
        await streamAiChat(
          {
            config_id: activeId || undefined,
            messages: history,
            contexts: contextsRef.current,
          },
          (event) => handleEvent(event, assistantId),
          controller.signal,
        );
      } catch (err) {
        if (!(err instanceof DOMException && err.name === "AbortError")) {
          appendText(assistantId, `\n\n> ${reportError(err, "对话失败")}`);
        }
      } finally {
        setMessages((prev) =>
          prev.map((item) =>
            item.id === assistantId ? { ...item, streaming: false } : item,
          ),
        );
        sendingRef.current = false;
        abortRef.current = null;
        setSending(false);
      }
    },
    [activeId, appendText, handleEvent],
  );

  const stop = useCallback(() => abortRef.current?.abort(), []);

  const clear = useCallback(() => {
    stop();
    setMessages([]);
    setContexts([]);
  }, [stop]);

  const addContext = useCallback((item: AiContextItem) => {
    setContexts((prev) => [
      ...prev.filter((one) => one.kind !== item.kind),
      item,
    ]);
  }, []);

  const removeContext = useCallback((index: number) => {
    setContexts((prev) => prev.filter((_, i) => i !== index));
  }, []);

  const approve = useCallback(
    async (approvalId: string) => {
      const found = messagesRef.current
        .flatMap((item) => item.commands)
        .find((cmd) => cmd.suggestion.approval_id === approvalId);
      if (!found || found.status !== "pending") return;
      setCommandStatus(approvalId, "running");
      try {
        const result = await executeAiCommand({
          approval_id: approvalId,
          cmd: found.suggestion.cmd,
          cwd: found.suggestion.cwd,
        });
        setCommandStatus(
          approvalId,
          result.blocked ? "blocked" : result.ok ? "success" : "failed",
          result,
        );
        if (result.blocked) message.warning(result.message);
      } catch (err) {
        setCommandStatus(approvalId, "failed", {
          ok: false,
          output: "",
          exit_code: -1,
          cost_ms: 0,
          blocked: false,
          message: reportError(err, "命令执行失败"),
        });
      }
    },
    [setCommandStatus],
  );

  const ignore = useCallback(
    (approvalId: string) => setCommandStatus(approvalId, "ignored"),
    [setCommandStatus],
  );

  const pendingCount = useMemo(
    () =>
      messages.reduce(
        (total, item) =>
          total +
          item.commands.filter((cmd) => cmd.status === "pending").length,
        0,
      ),
    [messages],
  );

  return {
    messages,
    sending,
    contexts,
    pendingCount,
    send,
    stop,
    clear,
    addContext,
    removeContext,
    approve,
    ignore,
  };
}
