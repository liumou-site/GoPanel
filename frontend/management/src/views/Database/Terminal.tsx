/**
 * 数据库实例 Web 终端（新标签页全屏）
 *
 * 参考 1Panel 的「数据库 → 终端」：纳管实例点一下就能进命令行，凭据自动登录。
 * - 后端按实例来源选通道：本机容器走 docker exec，宿主机/远程走本机 PTY；
 * - 二进制帧为终端数据，文本帧为 { type: "resize" } 控制消息；
 * - 票据一次性（60 秒），由登录态接口签发，WS 地址随节点选择加 /node/<uuid> 前缀。
 */
import { useEffect, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { Terminal } from "@xterm/xterm";
import { FitAddon } from "@xterm/addon-fit";
import { nodeScopedWsUrl } from "@/api/client";
import "@xterm/xterm/css/xterm.css";
import "../Bastion/terminal.css";

type TerminalState = "connecting" | "connected" | "closed" | "error";

export default function DatabaseTerminal() {
  const { id } = useParams<{ id: string }>();
  const [searchParams] = useSearchParams();
  const ticket = searchParams.get("ticket") || "";
  const name = searchParams.get("name") || "";
  const cli = searchParams.get("cli") || "";
  const containerRef = useRef<HTMLDivElement | null>(null);
  const [state, setState] = useState<TerminalState>("connecting");
  const [errorMsg, setErrorMsg] = useState("");

  useEffect(() => {
    const container = containerRef.current;
    if (!ticket || !id || !container) {
      setState("error");
      setErrorMsg(
        ticket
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

    const wsUrl = `${nodeScopedWsUrl("/manager/database/terminal")}?ticket=${encodeURIComponent(ticket)}&cols=${term.cols}&rows=${term.rows}`;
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
      term.write(
        typeof ev.data === "string" ? ev.data : new Uint8Array(ev.data),
      );
    };
    ws.onclose = () => {
      if (!opened) {
        setState("error");
        setErrorMsg(
          "终端连接失败（票据可能已过期或数据库不可达），请回到数据库页面重新发起终端",
        );
      } else {
        setState("closed");
      }
      term.writeln("\r\n\x1b[31m连接已断开，可关闭此标签页。\x1b[0m");
    };
    ws.onerror = () => {
      setState("error");
      setErrorMsg(
        "终端连接失败（票据可能已过期或数据库不可达），请回到数据库页面重新发起终端",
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
  }, [id, ticket]);

  const title = name ? `${name}（数据库终端）` : `数据库终端 #${id ?? ""}`;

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
        {cli && (
          <span style={{ fontSize: 12, color: "#8a8a8a" }}>
            {cli.split("/").pop()}
          </span>
        )}
        <Link className="bastion-terminal-back" to="/manager/database">
          返回数据库
        </Link>
      </header>
      {state === "error" && errorMsg && (
        <div className="bastion-terminal-error">{errorMsg}</div>
      )}
      <div ref={containerRef} className="bastion-terminal-body" />
    </div>
  );
}
