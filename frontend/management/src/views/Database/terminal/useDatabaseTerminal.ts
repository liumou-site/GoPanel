/**
 * 数据库终端 WS 生命周期：二进制输入、控制帧、指数退避重连、会话附着回放。
 *
 * 与 1Panel 的 Session/attachment 同款：票据一次性，断线后重新签票并把
 * session_id 带上，服务端附着到保留的 PTY 并回放输出；会话已失效时清空
 * session_id 回退为全新会话。控制帧只在文本帧里传，终端数据一律二进制。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { reportError } from "@/utils/error";
import { nodeScopedWsUrl } from "@/api/client";
import { pushTerminalOutput } from "@/utils/terminalBuffer";
import {
  closeTerminalSession,
  createDatabaseTerminalTicket,
} from "@/api/database";
import type { DBTerminalTicket } from "@/types/database/response";

export type DatabaseTerminalState =
  "connecting" | "connected" | "reconnecting" | "closed" | "error";

const MAX_RETRIES = 20;

interface TerminalActions {
  reconnect: () => void;
  switchInstance: (uuid: string) => Promise<DBTerminalTicket>;
  sendText: (text: string) => void;
}

export function useDatabaseTerminal(instanceId: string, initialTicket: string) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const actionsRef = useRef<TerminalActions | null>(null);
  const [state, setState] = useState<DatabaseTerminalState>("connecting");
  const [errorMsg, setErrorMsg] = useState("");
  const [sessionId, setSessionId] = useState("");

  useEffect(() => {
    const container = containerRef.current;
    if (!container || !initialTicket) {
      setState("error");
      setErrorMsg(
        initialTicket
          ? "连接参数缺失，请回到数据库页面重新发起终端"
          : "缺少连接票据（或票据已被使用），请回到数据库页面重新发起终端",
      );
      return;
    }

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 14,
      fontFamily: "Menlo, Consolas, 'Courier New', monospace",
      scrollback: 5000,
      theme: {
        background: "#0F1115",
        foreground: "#D4D4D4",
        cursor: "#22D3EE",
        selectionBackground: "rgba(124, 58, 237, 0.45)",
      },
    });
    const fit = new FitAddon();
    term.loadAddon(fit);
    term.open(container);
    try {
      fit.fit();
    } catch {
      // 容器尺寸为 0 时忽略
    }
    term.writeln("\x1b[36m正在建立连接...\x1b[0m");

    let currentInstance = instanceId;
    let currentSession = "";
    let ws: WebSocket | null = null;
    let dataSub: { dispose(): void } | null = null;
    let retryTimer: number | null = null;
    let retries = 0;
    let disposed = false;

    const sendBinary = (text: string) => {
      if (ws?.readyState === WebSocket.OPEN) {
        ws.send(new TextEncoder().encode(text));
      }
    };
    const sendResize = () => {
      if (ws?.readyState === WebSocket.OPEN) {
        ws.send(
          JSON.stringify({
            type: "resize",
            cols: term.cols,
            rows: term.rows,
          }),
        );
      }
    };

    const openConnection = (ticket: string) => {
      if (disposed) return;
      const url = `${nodeScopedWsUrl("/manager/database/terminal")}?ticket=${encodeURIComponent(ticket)}&cols=${term.cols}&rows=${term.rows}`;
      const conn = new WebSocket(url);
      conn.binaryType = "arraybuffer";
      ws = conn;

      conn.onopen = () => {
        retries = 0;
        setState("connected");
        setErrorMsg("");
        sendResize();
        term.focus();
      };
      conn.onmessage = (ev: MessageEvent) => {
        if (typeof ev.data === "string") {
          try {
            const frame = JSON.parse(ev.data) as {
              type?: string;
              session_id?: string;
              message?: string;
            };
            if (frame.type === "session" && frame.session_id) {
              currentSession = frame.session_id;
              setSessionId(frame.session_id);
            } else if (frame.type === "closed") {
              currentSession = "";
              setSessionId("");
              term.writeln(
                `\r\n\x1b[33m会话已结束（${frame.message ?? "unknown"}）\x1b[0m`,
              );
            }
          } catch {
            term.write(ev.data); // 非 JSON 文本（兼容旧服务端）
          }
          return;
        }
        const data = new Uint8Array(ev.data as ArrayBuffer);
        pushTerminalOutput(data);
        term.write(data);
      };
      conn.onerror = () => {
        setState("reconnecting");
      };
      conn.onclose = (ev: CloseEvent) => {
        if (disposed || ws !== conn) return; // 切换实例时忽略旧连接
        ws = null;
        if (ev.code === 4409) {
          setState("error");
          setErrorMsg("该会话已在其它窗口打开，请关闭其它窗口后重试");
          return;
        }
        // 管理员强制关闭/会话过期：不能自动重连出一个新会话，否则「关闭」形同虚设
        if (/force_closed|expired/.test(ev.reason ?? "")) {
          setState("closed");
          setErrorMsg("该终端会话已被结束，请回到数据库页面重新发起终端");
          return;
        }
        if (ev.code === 4404) {
          // PTY 正常退出或会话失效：清空 ID，下次签票自动新建会话
          currentSession = "";
          setSessionId("");
        }
        scheduleReconnect();
      };
    };

    const scheduleReconnect = () => {
      if (disposed) return;
      if (retries >= MAX_RETRIES) {
        setState("error");
        setErrorMsg("重连次数过多，请检查网络或手动重连");
        return;
      }
      const delay = Math.min(1000 * 2 ** retries, 8000);
      retries += 1;
      setState("reconnecting");
      term.writeln(`\r\n\x1b[33m连接中断，${delay / 1000}s 后重连…\x1b[0m`);
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      retryTimer = window.setTimeout(async () => {
        if (disposed) return;
        try {
          const t = await createDatabaseTerminalTicket(
            currentInstance,
            currentSession || undefined,
          );
          openConnection(t.ticket);
        } catch (err) {
          setErrorMsg(reportError(err, "重连失败"));
          scheduleReconnect();
        }
      }, delay);
    };

    const reconnect = () => {
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      retries = 0;
      setState("connecting");
      createDatabaseTerminalTicket(currentInstance, currentSession || undefined)
        .then((t) => openConnection(t.ticket))
        .catch((err) => {
          setState("error");
          setErrorMsg(reportError(err, "重连失败"));
        });
    };

    const switchInstance = async (uuid: string) => {
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      if (currentSession) {
        closeTerminalSession(currentSession).catch(() => undefined);
      }
      const old = ws;
      ws = null;
      old?.close();
      currentInstance = uuid;
      currentSession = "";
      setSessionId("");
      retries = 0;
      term.reset();
      term.writeln("\x1b[36m已切换实例，正在重新连接...\x1b[0m");
      setState("connecting");
      const t = await createDatabaseTerminalTicket(uuid);
      openConnection(t.ticket);
      return t;
    };

    actionsRef.current = {
      reconnect,
      switchInstance,
      sendText: sendBinary,
    };
    dataSub = term.onData(sendBinary);

    const doFit = () => {
      try {
        fit.fit();
      } catch {
        // ignore
      }
      sendResize();
    };
    window.addEventListener("resize", doFit);
    const ro = new ResizeObserver(doFit);
    ro.observe(container);

    openConnection(initialTicket);

    return () => {
      disposed = true;
      if (retryTimer !== null) window.clearTimeout(retryTimer);
      window.removeEventListener("resize", doFit);
      ro.disconnect();
      dataSub?.dispose();
      // 页面关闭时尽力结束会话；失败由服务端 30 分钟宽限期兜底
      if (currentSession) {
        closeTerminalSession(currentSession).catch(() => undefined);
      }
      ws?.close();
      term.dispose();
      actionsRef.current = null;
    };
    // 票据仅首次挂载使用；后续由 hook 内部重签，实例切换走 switchInstance
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialTicket]);

  const reconnect = useCallback(() => actionsRef.current?.reconnect(), []);
  const sendText = useCallback(
    (text: string) => actionsRef.current?.sendText(text),
    [],
  );
  const switchInstance = useCallback((uuid: string) => {
    if (!actionsRef.current) return Promise.reject(new Error("终端未就绪"));
    return actionsRef.current.switchInstance(uuid);
  }, []);

  return {
    containerRef,
    state,
    errorMsg,
    sessionId,
    reconnect,
    sendText,
    switchInstance,
  };
}
