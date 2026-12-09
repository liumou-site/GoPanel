/**
 * SSE 增量合批：模型每个 token 一个事件，逐条 setState 会让整段 Markdown
 * 反复重解析（O(n²)），这里按固定窗口合并成一次渲染。
 *
 * 从 useAiAssistant 拆出，既控制单文件行数，也让「合批窗口 / 顺序保证」
 * 这一独立性较强的逻辑可以单独阅读与调整。
 */
import { useCallback, useEffect, useRef } from "react";

/** 合批窗口（毫秒）：约 16 次/秒的渲染频率，肉眼仍是逐字效果 */
const DELTA_FLUSH_MS = 60;

interface DeltaBuffer {
  /** append 累积一段增量（同一消息的连续增量会合并） */
  append: (id: string, text: string) => void;
  /** flush 立即把累积内容写进消息（保证命令 / 结束事件先落文本） */
  flush: () => void;
}

/**
 * useDeltaBuffer 返回增量缓冲器；commit 由调用方提供，负责真正写入消息状态。
 * 组件卸载时清掉待触发的定时器（已卸载组件不需要再 flush）。
 */
export function useDeltaBuffer(
  commit: (id: string, text: string) => void,
): DeltaBuffer {
  const pendingRef = useRef<{ id: string; text: string } | null>(null);
  const timerRef = useRef<number | null>(null);

  const clearTimer = useCallback(() => {
    if (timerRef.current != null) {
      window.clearTimeout(timerRef.current);
      timerRef.current = null;
    }
  }, []);

  const flush = useCallback(() => {
    clearTimer();
    const pending = pendingRef.current;
    if (!pending) return;
    pendingRef.current = null;
    commit(pending.id, pending.text);
  }, [clearTimer, commit]);

  useEffect(() => clearTimer, [clearTimer]);

  const append = useCallback(
    (id: string, text: string) => {
      if (!text) return;
      const pending = pendingRef.current;
      if (pending && pending.id === id) {
        pending.text += text;
      } else {
        // 切换消息前先把上一条的增量落盘，避免文本串到错误气泡
        flush();
        pendingRef.current = { id, text };
      }
      if (timerRef.current == null) {
        timerRef.current = window.setTimeout(() => {
          timerRef.current = null;
          flush();
        }, DELTA_FLUSH_MS);
      }
    },
    [flush],
  );

  return { append, flush };
}
