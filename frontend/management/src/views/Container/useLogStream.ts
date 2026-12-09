/**
 * 容器 / 编排日志 WebSocket 流 hook
 *
 * 流程：签发一次性票据 → 建立 WebSocket → 下发查询配置 → 接收日志帧。
 * 配置变化时通过同一条连接重新下发（服务端停旧流起新流，无需重连）；
 * 连接异常断开时自动重试（最多 3 次）。日志行本地缓冲、定时批量刷新，
 * 只保留最近 MAX_LINES 行，避免长时间追踪把内存撑爆。
 *
 * 远程节点：选中受管节点时 WS 地址自动带 /node/<uuid> 前缀（nodeScopedWsUrl），
 * 票据经反代 REST 由目标节点签发、WS 经主节点隧道由目标节点核销；切换节点
 * 时按节点 UUID 重建连接，避免追到上一台机器的日志。
 */
import { useEffect, useRef, useState } from "react";
import { nodeScopedWsUrl } from "@/api/client";
import { createDockerLogTicket } from "@/api/container";
import { useNode } from "@/context/NodeContext";
import type { DockerLogFrame, DockerLogQuery } from "@/types/container/logs";

/** 本地保留的最大行数（超出丢弃最早的行） */
const MAX_LINES = 5000;
/** 缓冲刷新间隔（毫秒） */
const FLUSH_INTERVAL = 150;
/** 异常断开后的最大自动重试次数 */
const MAX_RETRY = 3;

export type LogStreamStatus =
  "idle" | "connecting" | "streaming" | "done" | "error";

export interface LogStreamLine {
  container?: string;
  data: string;
}

/** 完整的日志流配置（目标 + 查询参数） */
export type LogStreamConfig = DockerLogQuery & {
  type: "container" | "compose";
  container?: string;
  compose?: string;
  /** 编排项目所属引擎端点（type=compose 时用于路由到目标引擎） */
  endpoint?: string;
};

export function useLogStream(config: LogStreamConfig) {
  const [lines, setLines] = useState<LogStreamLine[]>([]);
  const [status, setStatus] = useState<LogStreamStatus>("idle");
  const [error, setError] = useState("");

  const wsRef = useRef<WebSocket | null>(null);
  const bufRef = useRef<LogStreamLine[]>([]);
  const configRef = useRef(config);
  const aliveRef = useRef(true);
  const retryRef = useRef(0);
  const retryTimerRef = useRef<number | null>(null);
  // 节点 UUID 参与连接生命周期：切换节点（含本机 ↔ 远程）时重建连接
  const { current } = useNode();
  const nodeKey = current?.uuid ?? "";

  configRef.current = config;

  /** 清空内容并重置状态（配置切换时调用） */
  const reset = () => {
    bufRef.current = [];
    setLines([]);
    setError("");
  };

  useEffect(() => {
    aliveRef.current = true;

    const flush = () => {
      if (!aliveRef.current || bufRef.current.length === 0) return;
      const pending = bufRef.current;
      bufRef.current = [];
      setLines((prev) => {
        const next = prev.concat(pending);
        return next.length > MAX_LINES
          ? next.slice(next.length - MAX_LINES)
          : next;
      });
    };
    const timer = window.setInterval(flush, FLUSH_INTERVAL);

    const connect = () => {
      if (!aliveRef.current) return;
      setStatus("connecting");
      createDockerLogTicket()
        .then(({ ticket }) => {
          if (!aliveRef.current) return;
          const url = `${nodeScopedWsUrl("/manager/container/log_stream")}?ticket=${encodeURIComponent(ticket)}`;
          const ws = new WebSocket(url);
          wsRef.current = ws;
          ws.onopen = () => {
            retryRef.current = 0;
            setStatus("streaming");
            ws.send(JSON.stringify(configRef.current));
          };
          ws.onmessage = (ev) => {
            let frame: DockerLogFrame;
            try {
              frame = JSON.parse(ev.data as string);
            } catch {
              return;
            }
            if (frame.event === "line") {
              bufRef.current.push({
                container: frame.container,
                data: frame.data ?? "",
              });
            } else if (frame.event === "start") {
              setStatus("streaming");
            } else if (frame.event === "error") {
              setError(frame.data || "日志流错误");
            } else if (frame.event === "end") {
              setStatus((prev) => (prev === "error" ? prev : "done"));
            }
          };
          ws.onclose = () => {
            wsRef.current = null;
            if (!aliveRef.current) return;
            // 追踪模式下异常断开自动重试；达到上限后报错
            if (retryRef.current < MAX_RETRY) {
              retryRef.current += 1;
              setStatus("connecting");
              retryTimerRef.current = window.setTimeout(connect, 1000);
            } else {
              setStatus("error");
              setError("日志流连接已断开，请调整条件后重试");
            }
          };
          ws.onerror = () => ws.close();
        })
        .catch((e) => {
          if (!aliveRef.current) return;
          setStatus("error");
          setError(`建立日志流连接失败`);
          void e;
        });
    };

    connect();

    return () => {
      aliveRef.current = false;
      window.clearInterval(timer);
      if (retryTimerRef.current) {
        window.clearTimeout(retryTimerRef.current);
        retryTimerRef.current = null;
      }
      wsRef.current?.close();
      wsRef.current = null;
      setStatus("idle");
    };
    // 目标（类型 + 容器 / 编排名）与节点变化才重建连接；查询参数变化走 sendConfig
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [config.type, config.container, config.compose, nodeKey]);

  useEffect(() => {
    // 查询参数变化：连接可用时原地下发新配置（服务端停旧流起新流）
    reset();
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(config));
      setStatus("streaming");
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [
    config.tail,
    config.since,
    config.until,
    config.timestamps,
    config.follow,
  ]);

  return { lines, status, error };
}
