/**
 * 堡垒机 Web 终端（新标签页全屏）
 *
 * 通过一次性票据建立 WebSocket 通道，后端桥接目标主机 SSH Shell：
 * - 二进制帧为终端数据；文本帧为 { type: "resize" } 控制消息
 * - FitAddon 自适应容器尺寸，resize 时通知后端 WindowChange
 */
import { useEffect, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import "./terminal.css";
import { pushTerminalOutput } from "@/utils/terminalBuffer";
import TerminalWatermark, { type WatermarkConfig } from "./TerminalWatermark";

type TerminalState = "connecting" | "connected" | "closed" | "error";

export default function BastionTerminal() {
  const { uuid } = useParams<{ uuid: string }>();
  const [searchParams] = useSearchParams();
  const ticket = searchParams.get("ticket") || "";
  const name = searchParams.get("name") || "";
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [state, setState] = useState<TerminalState>("connecting");
  const [errorMsg, setErrorMsg] = useState("");
  const [watermark, setWatermark] = useState<WatermarkConfig | null>(null);

  useEffect(() => {
    const container = containerRef.current;
    if (!ticket || !uuid || !container) {
      setState("error");
      setErrorMsg(
        ticket
          ? "连接参数缺失，请回到堡垒机页面重新发起连接"
          : "缺少连接票据（或票据已被使用），请回到堡垒机页面重新发起连接",
      );
      return;
    }

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 14,
      fontFamily: "Menlo, Consolas, 'Courier New', monospace",
      scrollback: 5000,
      theme: {
        background: "#1e1e1e",
        foreground: "#d4d4d4",
        cursor: "#aeafad",
        selectionBackground: "#264f78",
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

    const proto = location.protocol === "https:" ? "wss" : "ws";
    const base = import.meta.env.BASE_URL || "/";
    const wsUrl = `${proto}://${location.host}${base}api/bastion/terminal?ticket=${encodeURIComponent(ticket)}&cols=${term.cols}&rows=${term.rows}`;
    const ws = new WebSocket(wsUrl);
    ws.binaryType = "arraybuffer";
    let opened = false;

    const sendResize = () => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(
          JSON.stringify({ type: "resize", cols: term.cols, rows: term.rows }),
        );
      }
    };

    ws.onopen = () => {
      opened = true;
      setState("connected");
      term.focus();
      sendResize();
    };
    ws.onmessage = (ev) => {
      if (typeof ev.data === "string") {
        // 文本帧是控制消息：水印配置（resize 回执前端不处理）
        try {
          const frame = JSON.parse(ev.data) as {
            type?: string;
            enabled?: boolean;
          };
          if (frame?.type === "watermark" && frame.enabled) {
            setWatermark(frame as unknown as WatermarkConfig);
          }
        } catch {
          // 无法解析的文本帧直接忽略（终端数据一律走二进制帧）
        }
        return;
      }
      const data = new Uint8Array(ev.data);
      pushTerminalOutput(data);
      term.write(data);
    };
    ws.onclose = () => {
      if (!opened) {
        setState("error");
        setErrorMsg(
          "终端连接失败（票据可能已过期或主机不可达），请回到堡垒机页面重新发起连接",
        );
      } else {
        setState("closed");
      }
      term.writeln("\r\n\x1b[31m连接已断开，可关闭此标签页。\x1b[0m");
    };
    ws.onerror = () => {
      setState("error");
      setErrorMsg(
        "终端连接失败（票据可能已过期或主机不可达），请回到堡垒机页面重新发起连接",
      );
    };

    const onData = term.onData((data) => {
      if (ws.readyState === WebSocket.OPEN) {
        ws.send(data);
      }
    });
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

    return () => {
      window.removeEventListener("resize", doFit);
      ro.disconnect();
      onData.dispose();
      ws.close();
      term.dispose();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [uuid, ticket]);
  // state 仅用于渲染，不参与连接生命周期

  const title = name ? `${name}（SSH 终端）` : `SSH 终端 #${uuid ?? ""}`;

  return (
    <div className="bastion-terminal-page">
      <header className="bastion-terminal-bar">
        <span className="bastion-terminal-title">{title}</span>
        <span className={`bastion-terminal-state state-${state}`}>
          {state === "connecting" && "连接中"}
          {state === "connected" && "已连接"}
          {state === "closed" && "已断开"}
          {state === "error" && "连接失败"}
        </span>
        <Link className="bastion-terminal-back" to="/manager/bastion">
          返回堡垒机
        </Link>
      </header>
      {state === "error" && errorMsg && (
        <div className="bastion-terminal-error">{errorMsg}</div>
      )}
      <div className="bastion-terminal-stage">
        <div ref={containerRef} className="bastion-terminal-body" />
        <TerminalWatermark config={watermark} />
      </div>
    </div>
  );
}
