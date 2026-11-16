/**
 * 远程桌面连接生命周期
 *
 * 与宿主机终端（views/SSH/Terminal.tsx）同构：一次性票据 → WebSocket → 服务端泵接。
 * 差别在于浏览器侧用的是 Apache Guacamole 的 JS 客户端：
 * - 握手（select / args / connect / ready）由后端完成，前端只负责交互阶段；
 * - WebSocketTunnel 会把 connect(data) 的 data 拼成查询串，并以子协议 guacamole 建连；
 * - 服务端在建连后立即下发一条空 opcode 的隧道内部帧，tunnel 收到后才进入 OPEN，
 *   在此之前所有键鼠事件都会被丢弃 —— 因此「已连接」以 Client 状态 3 为准。
 *
 * 画布自适应：远端（宿主机桌面）分辨率固定，按容器尺寸等比缩放，
 * 鼠标坐标由 sendMouseState(state, true) 用 display.getScale() 折算回远端坐标。
 */
import { useCallback, useEffect, useRef, useState } from "react";
import {
  Client,
  Keyboard,
  Mouse,
  StringReader,
  StringWriter,
  WebSocketTunnel,
} from "@hobbyfarm-org/guacamole-common-js";
import type { InputStream } from "@hobbyfarm-org/guacamole-common-js";

/** 连接状态（与终端页一致的四态） */
export type DesktopConnState = "connecting" | "connected" | "closed" | "error";

/** Guacamole.Client 的连接状态码（0 空闲 / 1 连接中 / 2 等待 / 3 已连接 / 4 断开中 / 5 已断开） */
const CLIENT_STATE_IDLE = 0;
const CLIENT_STATE_CONNECTED = 3;
const CLIENT_STATE_DISCONNECTING = 4;
const CLIENT_STATE_DISCONNECTED = 5;

/** 初始画布尺寸夹取范围（与后端 desktopMinSize/desktopMaxSize 对齐） */
const MIN_CANVAS = 640;
/** 初始画布尺寸上限 */
const MAX_CANVAS = 4096;

/** useGuacamole 入参 */
interface GuacamoleParams {
  /** 一次性连接票据 */
  ticket: string;
  /** 画布挂载容器 */
  containerRef: React.RefObject<HTMLDivElement | null>;
}

/** useGuacamole 返回值 */
export interface GuacamoleSession {
  /** 连接状态 */
  state: DesktopConnState;
  /** 失败原因 */
  errorMsg: string;
  /** 剪贴板同步开关（关闭后不接收远端剪贴板，也不发送本地文本） */
  clipboardEnabled: boolean;
  /** 切换剪贴板同步 */
  toggleClipboard: (enabled: boolean) => void;
  /** 发送本地文本到远端剪贴板 */
  sendClipboard: (text: string) => boolean;
  /** 未能自动写入系统剪贴板时暂存的远端文本（需用户手动复制） */
  pendingClipboard: string;
  /** 清空暂存文本 */
  clearPendingClipboard: () => void;
}

/** useGuacamole 建立并维护一条远程桌面会话 */
export function useGuacamole({
  ticket,
  containerRef,
}: GuacamoleParams): GuacamoleSession {
  const [state, setState] = useState<DesktopConnState>("connecting");
  const [errorMsg, setErrorMsg] = useState("");
  const [clipboardEnabled, setClipboardEnabled] = useState(true);
  const [pendingClipboard, setPendingClipboard] = useState("");
  const clientRef = useRef<Client | null>(null);
  const clipboardRef = useRef(true);
  const connectedRef = useRef(false);

  /** 远端剪贴板 → 本机（非安全上下文或无权限时暂存，由页面提供手动复制） */
  const applyRemoteClipboard = useCallback((text: string) => {
    if (!text) return;
    if (!navigator.clipboard?.writeText) {
      setPendingClipboard(text);
      return;
    }
    navigator.clipboard.writeText(text).catch(() => setPendingClipboard(text));
  }, []);

  useEffect(() => {
    const container = containerRef.current;
    if (!ticket) {
      setState("error");
      setErrorMsg(
        "缺少连接票据（或票据已被使用），请回到远程桌面页重新发起连接",
      );
      return;
    }
    if (!container) return;

    const base = (import.meta.env.BASE_URL || "/").replace(/\/+$/, "/");
    const tunnelPath = `${base}api/desktop/ws`.replace(/\/+/g, "/");
    const tunnel = new WebSocketTunnel(tunnelPath);
    const client = new Client(tunnel);
    clientRef.current = client;
    connectedRef.current = false;

    const display = client.getDisplay();
    const canvas = display.getElement();
    canvas.className = "desktop-canvas";
    canvas.tabIndex = 0;
    container.appendChild(canvas);

    /** 按容器尺寸等比缩放画布（保持远端宽高比，四周留黑边） */
    const fit = () => {
      const width = container.clientWidth;
      const height = container.clientHeight;
      const remoteWidth = display.getWidth();
      const remoteHeight = display.getHeight();
      if (!width || !height || !remoteWidth || !remoteHeight) return;
      display.scale(Math.min(width / remoteWidth, height / remoteHeight));
    };
    const observer = new ResizeObserver(fit);
    observer.observe(container);
    display.onresize = () => fit();

    client.onstatechange = (next) => {
      if (next === CLIENT_STATE_CONNECTED) {
        connectedRef.current = true;
        setState("connected");
        fit();
        canvas.focus();
        return;
      }
      // 已建立过连接后收到空闲 / 断开中 / 已断开：必须落到 closed，
      // 否则服务端或 WS 关闭时页面会一直显示「已连接」。
      if (
        connectedRef.current &&
        (next === CLIENT_STATE_IDLE ||
          next === CLIENT_STATE_DISCONNECTING ||
          next === CLIENT_STATE_DISCONNECTED)
      ) {
        setState("closed");
      }
    };
    client.onerror = (status) => {
      setState("error");
      setErrorMsg(
        status?.message ||
          "远程桌面连接失败（票据可能已过期，或宿主机桌面 / guacd 不可用）",
      );
    };
    client.onclipboard = (stream: InputStream, mimetype: string) => {
      if (!clipboardRef.current || mimetype !== "text/plain") return;
      const reader = new StringReader(stream);
      let text = "";
      reader.ontext = (chunk) => {
        text += chunk;
      };
      reader.onend = () => applyRemoteClipboard(text);
    };

    // 键盘直接映射为 X11 keysym；返回 false 阻止浏览器默认行为（避免 Ctrl+W 等被拦截）
    const keyboard = new Keyboard(canvas);
    keyboard.onkeydown = (keysym) => {
      client.sendKeyEvent(1, keysym);
      return false;
    };
    keyboard.onkeyup = (keysym) => {
      client.sendKeyEvent(0, keysym);
    };

    // 鼠标事件由 Mouse 换算成画布坐标，再由 Client 按缩放比例折算成远端坐标
    const mouse = new Mouse(canvas);
    const sendPointer = () => client.sendMouseState(mouse.currentState, true);
    mouse.onmousedown = sendPointer;
    mouse.onmouseup = sendPointer;
    mouse.onmousemove = sendPointer;

    const width = clampCanvas(container.clientWidth);
    const height = clampCanvas(container.clientHeight);
    client.connect(
      `ticket=${encodeURIComponent(ticket)}&width=${width}&height=${height}&dpi=96`,
    );

    return () => {
      observer.disconnect();
      display.onresize = null;
      client.onclipboard = null;
      client.onstatechange = null;
      client.onerror = null;
      keyboard.onkeydown = null;
      keyboard.onkeyup = null;
      mouse.onmousedown = null;
      mouse.onmouseup = null;
      mouse.onmousemove = null;
      client.disconnect();
      canvas.remove();
      clientRef.current = null;
    };
  }, [ticket, containerRef, applyRemoteClipboard]);

  /** 切换剪贴板同步（本版客户端没有内置开关，由上行/下行两侧共同遵守） */
  const toggleClipboard = useCallback((enabled: boolean) => {
    clipboardRef.current = enabled;
    setClipboardEnabled(enabled);
    if (enabled) setPendingClipboard("");
  }, []);

  /** 发送本地文本到远端剪贴板 */
  const sendClipboard = useCallback((text: string) => {
    const client = clientRef.current;
    if (!client || !clipboardRef.current || !text) return false;
    const stream = client.createClipboardStream("text/plain");
    const writer = new StringWriter(stream);
    writer.sendText(text);
    writer.sendEnd();
    return true;
  }, []);

  /** 清空暂存文本 */
  const clearPendingClipboard = useCallback(() => setPendingClipboard(""), []);

  return {
    state,
    errorMsg,
    clipboardEnabled,
    toggleClipboard,
    sendClipboard,
    pendingClipboard,
    clearPendingClipboard,
  };
}

/** 初始画布尺寸夹取（后端同样会夹取，这里避免传明显越界的值） */
function clampCanvas(size: number): number {
  if (!size || size < MIN_CANVAS) return MIN_CANVAS;
  if (size > MAX_CANVAS) return MAX_CANVAS;
  return Math.round(size);
}
