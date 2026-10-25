/**
 * 主程序运行信息实时流 hook
 *
 * 与宿主机指标流（useHostMetricsStream）同一模式：登录态接口签发一次性
 * 票据 → WS 实时推送（默认 1 秒一帧，首帧立即下发），浏览器 WS 无法携带
 * Authorization 头，远程节点下握手只剩会话 Cookie 一条通道——失败时降级为
 * REST 轮询兜底（每 10 秒，REST 带 Bearer 不受会话影响），WS 恢复后自动退出。
 *
 * nodeUuid 非空时流恒定指向该节点（节点监控抽屉查看列表里任意节点），
 * 否则跟随当前选中节点（切节点自动重连到新节点）。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import { request } from "@/api/client";
import { createHostMetricsTicket, panelRuntimeStreamUrl } from "@/api/system";
import type { PanelRuntime } from "@/types/system/response";
import { reportError } from "@/utils/error";

/** WS 断开后的最大连续重试次数（超出置 error 并触发降级） */
const MAX_RETRY = 3;
/** WS 重试基础退避（毫秒，按次数线性退避） */
const RETRY_BASE_DELAY = 1000;
/** 降级轮询间隔（毫秒） */
const FALLBACK_INTERVAL = 10000;

export type PanelRuntimeStreamStatus =
  "idle" | "connecting" | "streaming" | "error";

export interface PanelRuntimeStream {
  /** 最新运行信息快照 */
  info: PanelRuntime | null;
  /** 连接状态：streaming=WS 实时推送；error=建连失败（已降级轮询） */
  status: PanelRuntimeStreamStatus;
  /** WS 不可用时是否已降级为定期轮询 */
  degraded: boolean;
  /** 数据源加载失败（REST 兜底也失败时的提示用） */
  error: string;
  /** 手动重连 */
  reconnect: () => void;
}

function wsSupported(): boolean {
  return typeof window !== "undefined" && "WebSocket" in window;
}

/** REST 兜底取一次运行信息（带 Bearer，路径按显式节点加前缀） */
async function fetchRuntimeOnce(nodeUuid: string): Promise<PanelRuntime> {
  return request<PanelRuntime>({
    url: nodeUuid ? `/node/${nodeUuid}/system/panel` : `/system/panel`,
    method: "GET",
  });
}

export function usePanelRuntimeStream(nodeUuid = ""): PanelRuntimeStream {
  const [info, setInfo] = useState<PanelRuntime | null>(null);
  const [status, setStatus] = useState<PanelRuntimeStreamStatus>("idle");
  const [degraded, setDegraded] = useState(false);
  const [error, setError] = useState("");
  const wsRef = useRef<WebSocket | null>(null);
  const retryTimerRef = useRef<number | null>(null);
  const retryRef = useRef(0);
  const aliveRef = useRef(true);
  // 连接代数：节点变化 / 手动重连时递增，旧代在途回调一律作废
  const genRef = useRef(0);

  const clearRetryTimer = useCallback(() => {
    if (retryTimerRef.current !== null) {
      window.clearTimeout(retryTimerRef.current);
      retryTimerRef.current = null;
    }
  }, []);

  const closeWs = useCallback(() => {
    const ws = wsRef.current;
    wsRef.current = null;
    if (ws) {
      ws.onopen = null;
      ws.onmessage = null;
      ws.onclose = null;
      ws.onerror = null;
      try {
        ws.close();
      } catch {
        // ignore
      }
    }
  }, []);

  const connectRef = useRef<() => void>(() => {});

  const scheduleRetry = useCallback(() => {
    if (retryRef.current < MAX_RETRY) {
      retryRef.current += 1;
      clearRetryTimer();
      retryTimerRef.current = window.setTimeout(
        () => connectRef.current(),
        RETRY_BASE_DELAY * retryRef.current,
      );
    } else {
      setStatus("error");
    }
  }, [clearRetryTimer]);

  const connect = useCallback(() => {
    clearRetryTimer();
    if (!aliveRef.current || !wsSupported()) {
      setStatus("error");
      return;
    }
    const gen = genRef.current;
    const stale = () => !aliveRef.current || gen !== genRef.current;
    setStatus("connecting");
    createHostMetricsTicket()
      .then(({ ticket }) => {
        if (stale()) return;
        const ws = new WebSocket(panelRuntimeStreamUrl(ticket, nodeUuid));
        wsRef.current = ws;
        ws.onopen = () => {
          if (stale()) return;
          retryRef.current = 0;
          setStatus("streaming");
          setDegraded(false);
        };
        ws.onmessage = (ev) => {
          if (stale() || typeof ev.data !== "string") return;
          let frame: { event: string; data?: PanelRuntime; message?: string };
          try {
            frame = JSON.parse(ev.data);
          } catch {
            return;
          }
          if (frame.event === "panel" && frame.data) {
            setInfo(frame.data);
            setError("");
          }
        };
        ws.onclose = () => {
          if (wsRef.current === ws) wsRef.current = null;
          if (stale()) return;
          scheduleRetry();
        };
        ws.onerror = () => {
          try {
            ws.close();
          } catch {
            // ignore
          }
        };
      })
      .catch((e) => {
        reportError(e, "签发运行信息流票据");
        if (stale()) return;
        scheduleRetry();
      });
  }, [nodeUuid, clearRetryTimer, scheduleRetry]);
  connectRef.current = connect;

  const reconnect = useCallback(() => {
    if (!aliveRef.current) return;
    retryRef.current = 0;
    genRef.current += 1;
    closeWs();
    connect();
  }, [connect, closeWs]);

  useEffect(() => {
    aliveRef.current = true;
    genRef.current += 1;
    setInfo(null);
    connect();
    return () => {
      aliveRef.current = false;
      clearRetryTimer();
      closeWs();
    };
  }, [connect, closeWs, clearRetryTimer]);

  // WS 连续失败时降级为 REST 定期轮询（远程节点 Cookie 缺失场景；
  // REST 带 Bearer 不受会话约束）。nodeUuid 指定节点时轮询同前缀。
  useEffect(() => {
    if (status !== "error") {
      setDegraded(false);
      return;
    }
    setDegraded(true);
    let alive = true;
    const load = async () => {
      try {
        const data = await fetchRuntimeOnce(nodeUuid);
        if (!alive) return;
        setInfo(data);
        setError("");
      } catch (e) {
        if (alive) setError(reportError(e, "读取面板运行信息"));
      }
    };
    void load();
    const timer = window.setInterval(() => void load(), FALLBACK_INTERVAL);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [status, nodeUuid]);

  return { info, status, degraded, error, reconnect };
}
