/**
 * 宿主机实时指标流 hook
 *
 * 流程：签发一次性票据 → 建立 WebSocket → 接收指标帧。
 * 相比 HTTP 轮询：连接常驻、服务端推帧节奏稳定（默认 1 秒），
 * 且不再每次重建请求/校验会话。
 *
 * 数据通道：
 *   - 本机：只走 WebSocket，不做 HTTP 轮询兜底（票据失败/断开按退避重试，
 *     超限置 error 由调用方提示并手动重连，保持实时性优先）；
 *   - 远程节点：WS 握手由主节点 `/node/<uuid>/...` 会话链（AuthRequired）把关，
 *     而浏览器 WS 无法携带 Authorization 头、只剩会话 Cookie 一条通道——
 *     Cookie 缺失/过期时握手 401，WS 即失败。此时自动降级为 REST 轮询
 *     （每 10 秒经反代取该节点指标，REST 带 Bearer 令牌不受会话影响），
 *     保证切到子节点后性能数据仍可见；WS 恢复或切回本机后自动退出降级。
 *
 * 远程节点：选中受管节点后 WS 地址自动带 /node/<uuid> 前缀（见
 * api/client/node.ts 的 nodeScopedWsUrl）——票据经反代 REST 由目标节点签发，
 * WS 经主节点隧道透传到目标节点核销，因此拿到的是**节点**的实时指标；
 * 切换节点时按节点 UUID 重建连接，避免沿用上一台的旧值。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  createHostMetricsTicket,
  getHostOverview,
  hostMetricsStreamUrl,
} from "@/api/system";
import { ALL_NODES } from "@/api/client";
import { useNode } from "@/context/NodeContext";
import type { HostMetrics } from "@/types/system/response";
import { reportError } from "@/utils/error";

/** WS 断开后的最大连续重试次数（超出置 error） */
const MAX_RETRY = 3;
/** WS 重试基础退避（毫秒，按次数线性退避） */
const RETRY_BASE_DELAY = 1000;
/** WS 降级为 REST 轮询的刷新间隔（毫秒，与节点监控抽屉的轮询节奏一致） */
const FALLBACK_INTERVAL = 10000;

export type HostMetricsStreamStatus =
  "idle" | "connecting" | "streaming" | "error";

export interface HostMetricsStream {
  /** 最新指标快照（仅 WS 推送） */
  metrics: HostMetrics | null;
  /** 连接状态：streaming=WS 流；error=建连或重连失败 */
  status: HostMetricsStreamStatus;
  /** 指标采集告警（非连接错误） */
  warnings: string[];
  /** WS 不可用时是否已降级为定期轮询（仅远程节点场景，本机保持仅 WS） */
  degraded: boolean;
  /** 手动重连（error 后恢复用）：重置重试计数并重新建连 */
  reconnect: () => void;
}

/**
 * 归一节点键：综合视图（ALL_NODES）与空值都表示「本机」。
 * 综合视图是前端虚拟节点，不能出现在任何 /node/<uuid>/ 路径里。
 */
function resolveNodeKey(uuid?: string): string {
  const key = (uuid || "").trim();
  return key === ALL_NODES ? "" : key;
}

/** 判断浏览器是否具备 WebSocket 能力 */
function wsSupported(): boolean {
  return typeof window !== "undefined" && "WebSocket" in window;
}

export function useHostMetricsStream(
  nodeUuid = "",
  enabled = true,
): HostMetricsStream {
  const [metrics, setMetrics] = useState<HostMetrics | null>(null);
  const [status, setStatus] = useState<HostMetricsStreamStatus>("idle");
  const [warnings, setWarnings] = useState<string[]>([]);
  const [degraded, setDegraded] = useState(false);
  // 节点 UUID 参与连接生命周期：显式指定（节点监控抽屉查看任意节点）优先，
  // 否则跟随当前选中节点；切换（含本机 ↔ 远程）时重建 WS。空串表示本机。
  //
  // 综合视图（ALL_NODES）必须归一成空串：它是一个「虚拟节点」，挂在 URL 上
  // 会被网关当成真实 UUID 反代，请求要么 404 要么落到别的机器上——早前这里
  // 把 "*" 原样当成节点键，票据/指标流在综合视图下就成了连不上的那一路。
  const { current } = useNode();
  const nodeKey = resolveNodeKey(nodeUuid !== "" ? nodeUuid : current?.uuid);
  // 远程节点（明确选中子节点）时 WS 的会话约束会退化：浏览器 WS 握手无法
  // 携带 Authorization 头，主节点 `/node/<uuid>/...` 会话链只能靠 Cookie 通过
  // （AuthRequired），Cookie 缺失/过期时握手 401 而 REST（带 Bearer）不受影响。
  // 此时降级为 REST 轮询兜底，保证性能数据仍可见。
  const isRemote = nodeKey !== "";

  const wsRef = useRef<WebSocket | null>(null);
  const retryTimerRef = useRef<number | null>(null);
  const retryRef = useRef(0);
  // aliveRef 标记 hook 生命周期：卸载后的一切回调直接返回，避免状态更新泄漏
  const aliveRef = useRef(true);
  // genRef 连接代数：每次节点切换重建 effect 时递增。票据签发是异步的，
  // 旧代在途票据解析后不得建连/更新状态，否则会拿到上一台节点的连接与数据
  const genRef = useRef(0);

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

  // connectRef 承载最新的 connect 实现：scheduleRetry 的定时回调经它触发，
  // 避免 connect ↔ scheduleRetry 的循环依赖（旧版降级重探同款模式）
  const connectRef = useRef<() => void>(() => {});

  /** 按退避节奏重试建连；超过上限置 error，由调用方提示用户 */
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

  /** 建立 WS 连接；票据失败或断开按退避重试，超限置 error */
  const connect = useCallback(() => {
    // 每次发起连接前清掉待重试的定时器，避免重试与重连同时建连
    clearRetryTimer();
    if (!enabled || !aliveRef.current || !wsSupported()) {
      setStatus(enabled ? "error" : "idle");
      return;
    }
    // 捕获当前代数：异步回调里校验，节点切换/卸载后旧代回调一律作废，
    // 否则旧节点的在途票据会建出上一台的连接并污染指标
    const gen = genRef.current;
    const stale = () => !aliveRef.current || gen !== genRef.current;
    setStatus("connecting");
    createHostMetricsTicket(nodeKey)
      .then(({ ticket }) => {
        if (stale()) return;
        const ws = new WebSocket(hostMetricsStreamUrl(ticket, nodeKey));
        wsRef.current = ws;

        ws.onopen = () => {
          if (stale()) return;
          retryRef.current = 0;
          setStatus("streaming");
        };
        ws.onmessage = (ev) => {
          if (stale() || typeof ev.data !== "string") return;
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
          // 仅当仍是当前连接时清引用，避免旧 socket 关闭误清新连接的引用
          if (wsRef.current === ws) wsRef.current = null;
          if (stale()) return;
          scheduleRetry();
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
        if (stale()) return;
        // 票据失败与断开同策略：退避重试，超限才置 error
        scheduleRetry();
      });
  }, [nodeKey, enabled, clearRetryTimer, scheduleRetry]);
  connectRef.current = connect;

  /** 手动重连：重置重试计数后走完整建连流程 */
  const reconnect = useCallback(() => {
    if (!aliveRef.current) return;
    retryRef.current = 0;
    connect();
  }, [connect]);

  useEffect(() => {
    aliveRef.current = true;
    genRef.current += 1;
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

  // WS 连续失败且处于远程节点：降级为 REST 定期轮询（REST 带 Bearer 令牌
  // 不受会话 Cookie 约束，与节点监控抽屉同一取数口径）；回到本机或 WS 恢复
  // （status 离开 error）时自动退出降级。
  useEffect(() => {
    if (!(status === "error" && isRemote)) {
      setDegraded(false);
      return;
    }
    setDegraded(true);
    let alive = true;
    const load = async () => {
      try {
        const overview = await getHostOverview(nodeKey);
        if (!alive) return;
        setMetrics(overview.metrics ?? null);
        setWarnings(overview.metrics?.warnings ?? []);
      } catch {
        // 单轮失败保持上一帧，下一轮重试；不打断降级
      }
    };
    void load();
    const timer = window.setInterval(() => void load(), FALLBACK_INTERVAL);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [status, isRemote, nodeKey, enabled]);

  return { metrics, status, warnings, degraded, reconnect };
}
