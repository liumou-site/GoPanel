/**
 * 宿主机 Web 终端（新标签页全屏）
 *
 * 通过一次性票据建立 WebSocket 通道，后端直接 fork PTY 运行本机 Shell
 * （不依赖 SSH 服务，sshd 停止/关闭时依然可用）：
 * - 二进制帧为终端数据；文本帧为 { type: "resize" } 控制消息
 * - FitAddon 自适应容器尺寸，resize 时通知后端 pty.Setsize
 */
import { useEffect, useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import "@xterm/xterm/css/xterm.css";
import { nodeScopedWsUrl } from "@/api/client";
import { pushTerminalOutput } from "@/utils/terminalBuffer";
import "../Bastion/terminal.css";
import TerminalAccessAlert from "./TerminalAccessAlert";

type TerminalState = "connecting" | "connected" | "closed" | "error";

export default function HostTerminal() {
  const [searchParams] = useSearchParams();
  const ticket = searchParams.get("ticket") || "";
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [state, setState] = useState<TerminalState>("connecting");
  const [errorMsg, setErrorMsg] = useState("");

  useEffect(() => {
    const container = containerRef.current;
    if (!ticket || !container) {
      setState("error");
      setErrorMsg(
        ticket
          ? "连接参数缺失，请回到 SSH 管理页重新发起连接"
          : "缺少连接票据（或票据已被使用），请回到 SSH 管理页重新发起连接",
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

    // 选中受管节点时经主节点反代到该节点的终端（票据由节点签发，绑定同一节点）
    const wsUrl = `${nodeScopedWsUrl("/ssh/terminal")}?ticket=${encodeURIComponent(ticket)}&cols=${term.cols}&rows=${term.rows}`;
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
      term.writeln(
        "\x1b[32m已连接宿主机 Shell（面板直接分派 PTY，不依赖 SSH 服务）\x1b[0m",
      );
      term.focus();
      sendResize();
    };
    ws.onmessage = (ev) => {
      const data =
        typeof ev.data === "string" ? ev.data : new Uint8Array(ev.data);
      pushTerminalOutput(data);
      term.write(data);
    };
    ws.onclose = () => {
      if (!opened) {
        setState("error");
        setErrorMsg(
          "终端连接失败（票据可能已过期），请回到 SSH 管理页重新发起连接",
        );
      } else {
        setState("closed");
      }
      term.writeln("\r\n\x1b[31m连接已断开，可关闭此标签页。\x1b[0m");
    };
    ws.onerror = () => {
      setState("error");
      setErrorMsg(
        "终端连接失败（票据可能已过期），请回到 SSH 管理页重新发起连接",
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
  }, [ticket]);
  // state 仅用于渲染，不参与连接生命周期

  const title = "宿主机终端（root Shell）";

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
        <Link className="bastion-terminal-back" to="/manager/ssh">
          返回 SSH 管理
        </Link>
      </header>
      {state === "error" && errorMsg && (
        <div className="bastion-terminal-error">{errorMsg}</div>
      )}
      {state === "error" && (
        <TerminalAccessAlert style={{ margin: "0 16px 16px" }} />
      )}
      <div ref={containerRef} className="bastion-terminal-body" />
    </div>
  );
}
