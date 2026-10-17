/**
 * 宿主机实时指标流 hook
 *
 * 流程：签发一次性票据 → 建立 WebSocket → 接收指标帧。
 * 相比 HTTP 轮询：连接常驻、服务端推帧节奏稳定（默认 1 秒），
 * 且不再每次重建请求/校验会话。
 *
 * 只走 WebSocket，不做 HTTP 轮询兜底：连接失败或断开按退避重连，
 * 超过重试上限即置 error 状态，由调用方提示用户，数据不再静默降级。
 *
 * 远程节点：选中受管节点后 WS 地址自动带 /node/<uuid> 前缀（见
 * api/client/node.ts 的 nodeScopedWsUrl）——票据经反代 REST 由目标节点签发，
 * WS 经主节点隧道透传到目标节点核销，因此拿到的是**节点**的实时指标；
 * 切换节点时按节点 UUID 重建连接，避免沿用上一台的旧值。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  createHostMetricsTicket,
  hostMetricsStreamUrl,
} from "@/api/system";
import { useNode } from "@/context/NodeContext";
import type { HostMetrics } from "@/types/system/response";
import { reportError } from "@/utils/error";

/** WS 断开后的最大连续重试次数（超出置 error，不再降级轮询） */
const MAX_RETRY = 3;
/** WS 重试基础退避（毫秒，按次数线性退避） */
const RETRY_BASE_DELAY = 1000;

export type HostMetricsStreamStatus =
  "idle" | "connecting" | "streaming" | "error";

export interface HostMetricsStream {
  /** 最新指标快照（仅 WS 推送） */
  metrics: HostMetrics | null;
  /** 连接状态：streaming=WS 流；error=建连或重连失败 */
  status: HostMetricsStreamStatus;
  /** 指标采集告警（非连接错误） */
  warnings: string[];
}

/** 判断浏览器是否具备 WebSocket 能力 */
function wsSupported(): boolean {
  return typeof window !== "undefined" && "WebSocket" in window;
}

export function useHostMetricsStream(): HostMetricsStream {
  const [metrics, setMetrics] = useState<HostMetrics | null>(null);
  const [status, setStatus] = useState<HostMetricsStreamStatus>("idle");
  const [warnings, setWarnings] = useState<string[]>([]);
  // 节点 UUID 参与连接生命周期：切换节点（含本机 ↔ 远程）时重建 WS，
  // 保证连到的是当前选中节点；空串表示本机
  const { current } = useNode();
  const nodeKey = current?.uuid ?? "";

  const wsRef = useRef<WebSocket | null>(null);
  const retryTimerRef = useRef<number | null>(null);
  const retryRef = useRef(0);
  // aliveRef 标记 hook 生命周期：卸载后的一切回调直接返回，避免状态更新泄漏
  const aliveRef = useRef(true);

  /** 清除待执行的 WS 重试定时器 */
  const clearRetryTimer = useCallback(() => {
    if (retryTimerRef.current !== null) {
      window.clearTimeout(retryTimerRef.current);
      retryTimerRef.current = null;
    }
  }, []);

  /** 关闭当前 WS（不触发重连） */
  const closeWs = useCallback(() => {
    const ws = wsRef.current;
    wsRef.current = null;
    if (ws) {
      // 置空回调后再关闭，避免 onclose 触发重连逻辑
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

  /** 建立 WS 连接；失败或断开按退避重试，超限置 error */
  const connect = useCallback(() => {
    // 每次发起连接前清掉待重试的定时器，避免重试与重连同时建连
    clearRetryTimer();
    if (!aliveRef.current || !wsSupported()) {
      setStatus("error");
      return;
    }
    setStatus("connecting");
    createHostMetricsTicket()
      .then(({ ticket }) => {
        if (!aliveRef.current) return;
        const ws = new WebSocket(hostMetricsStreamUrl(ticket));
        wsRef.current = ws;

        ws.onopen = () => {
          if (!aliveRef.current) return;
          retryRef.current = 0;
          setStatus("streaming");
        };
        ws.onmessage = (ev) => {
          if (!aliveRef.current || typeof ev.data !== "string") return;
          let frame: { event: string; data?: HostMetrics; message?: string };
          try {
            frame = JSON.parse(ev.data);
          } catch {
            return;
          }
          if (frame.event === "metrics" && frame.data) {
            setMetrics(frame.data);
            setWarnings(frame.data.warnings ?? []);
            setStatus("streaming");
          }
        };
        ws.onclose = () => {
          wsRef.current = null;
          if (!aliveRef.current) return;
          // 断开即按退避重连；超过上限置 error，由调用方提示用户
          if (retryRef.current < MAX_RETRY) {
            retryRef.current += 1;
            clearRetryTimer();
            retryTimerRef.current = window.setTimeout(
              connect,
              RETRY_BASE_DELAY * retryRef.current,
            );
          } else {
            setStatus("error");
          }
        };
        ws.onerror = () => {
          // 统一由 onclose 处理重连/报错，此处仅兜底关闭
          try {
            ws.close();
          } catch {
            // ignore
          }
        };
      })
      .catch((e) => {
        reportError(e, "签发实时指标票据");
        if (!aliveRef.current) return;
        setStatus("error");
      });
  }, [nodeKey, clearRetryTimer]);

  useEffect(() => {
    aliveRef.current = true;
    // 切换节点先清空上一台的指标：留着旧值会让人以为「新节点就是这个数」
    setMetrics(null);
    setWarnings([]);
    connect();
    return () => {
      aliveRef.current = false;
      clearRetryTimer();
      closeWs();
    };
  }, [connect, closeWs, clearRetryTimer]);

  return { metrics, status, warnings };
}
