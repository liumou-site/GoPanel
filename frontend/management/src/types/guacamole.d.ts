/**
 * @hobbyfarm-org/guacamole-common-js 类型声明
 *
 * 该包是 Apache Guacamole 官方 guacamole-common-js 的 ESM 再打包版（原
 * @philipab/guacamole-common 已被上游弃用，指向本包）。只发布 JS 不带类型
 * （package.json 无 types 字段），这里按本项目实际用到的 API 面手写最小声明：
 * Client / WebSocketTunnel / Display / Keyboard / Mouse / StringReader /
 * StringWriter。上游未使用的成员不声明，避免给出错误签名。
 *
 * 注意：本库的 WebSocketTunnel 会把 connect(data) 的 data 拼到 URL 查询串，
 * 并以子协议 "guacamole" 建连；服务端需回显该子协议（见后端 bridge.go）。
 */
declare module "@hobbyfarm-org/guacamole-common-js" {
  /** 状态码（错误信息） */
  export interface GuacamoleStatus {
    /** 状态码 */
    code: number;
    /** 可读信息 */
    message: string;
  }

  /** 鼠标状态（相对画布坐标与按键位） */
  export interface MouseState {
    /** 画布内 X 坐标 */
    x: number;
    /** 画布内 Y 坐标 */
    y: number;
    /** 左键按下 */
    left: boolean;
    /** 中键按下 */
    middle: boolean;
    /** 右键按下 */
    right: boolean;
    /** 滚轮上滚 */
    up: boolean;
    /** 滚轮下滚 */
    down: boolean;
  }

  /** 输出流（用于向上游写数据，如剪贴板） */
  export class OutputStream {
    /** 流索引 */
    index: number;
    /** 发送一次 blob 数据 */
    sendBlob(data: string): void;
    /** 结束流 */
    sendEnd(): void;
  }

  /** 输入流（用于读取上游数据，如剪贴板） */
  export class InputStream {
    /** 流索引 */
    index: number;
    /** 确认已消费的字节数（流控） */
    sendAck(count: number): void;
  }

  /** 文本写入器：把字符串分片写入输出流 */
  export class StringWriter {
    constructor(stream: OutputStream);
    /** 写入文本 */
    sendText(text: string): void;
    /** 结束写入 */
    sendEnd(): void;
  }

  /** 文本读取器：把输入流拼成字符串 */
  export class StringReader {
    constructor(stream: InputStream);
    /** 收到文本片段 */
    ontext: ((text: string) => void) | null;
    /** 文本接收完毕 */
    onend: (() => void) | null;
  }

  /** 远端画布 */
  export class Display {
    /** 画布 DOM 容器（挂载到页面即可显示画面） */
    getElement(): HTMLElement;
    /** 远端画面宽（未收到首帧前为 0） */
    getWidth(): number;
    /** 远端画面高 */
    getHeight(): number;
    /** 当前缩放比例 */
    getScale(): number;
    /** 按比例缩放画布（保持远端宽高比，由页面计算 scale） */
    scale(scale: number): void;
    /** 显示/隐藏远端光标 */
    showCursor(show: boolean): void;
    /** 远端分辨率变化回调 */
    onresize: ((width: number, height: number) => void) | null;
  }

  /** WebSocket 隧道（子协议 guacamole，data 以查询串形式随建连发出） */
  export class WebSocketTunnel {
    constructor(url: string);
    /** 建立连接；data 为查询串（如 ticket=...&width=1280） */
    connect(data?: string): void;
    /** 主动断开 */
    disconnect(): void;
    /** 服务端下发的会话 uuid */
    uuid: string | null;
  }

  /** Guacamole 客户端：交互阶段（绘图 / 输入 / 剪贴板） */
  export class Client {
    constructor(tunnel: WebSocketTunnel);
    /** 连接（data 透传给 tunnel，作为查询串） */
    connect(data?: string): void;
    /** 断开 */
    disconnect(): void;
    /** 取远端画布 */
    getDisplay(): Display;
    /** 上报客户端视口尺寸 */
    sendSize(width: number, height: number): void;
    /** 发送按键事件（pressed: 1 按下 / 0 抬起，keysym 为 X11 keysym） */
    sendKeyEvent(pressed: number, keysym: number): void;
    /** 发送鼠标状态（applyDisplayScale 时自动按缩放折算坐标） */
    sendMouseState(state: MouseState, applyDisplayScale?: boolean): void;
    /** 创建上行剪贴板流（写文本用） */
    createClipboardStream(mimetype: string): OutputStream;
    /** 下行剪贴板回调 */
    onclipboard: ((stream: InputStream, mimetype: string) => void) | null;
    /** 错误回调 */
    onerror: ((status: GuacamoleStatus) => void) | null;
    /** 状态变化回调（0 空闲 / 1 连接中 / 2 等待 / 3 已连接 / 4 断开中 / 5 已断开） */
    onstatechange: ((state: number) => void) | null;
  }

  /** 键盘事件源（keysym 直通远端） */
  export class Keyboard {
    constructor(element: Document | HTMLElement);
    /** 按下（返回 false 阻止浏览器默认行为） */
    onkeydown: ((keysym: number) => boolean | void) | null;
    /** 抬起 */
    onkeyup: ((keysym: number) => void) | null;
    /** 重置内部按下状态（失焦时调用） */
    reset(): void;
  }

  /** 鼠标事件源（相对挂载元素换算坐标） */
  export class Mouse {
    constructor(element: HTMLElement);
    /** 当前鼠标状态 */
    currentState: MouseState;
    /** 按下 */
    onmousedown: ((state: MouseState) => void) | null;
    /** 抬起 */
    onmouseup: ((state: MouseState) => void) | null;
    /** 移动 */
    onmousemove: ((state: MouseState) => void) | null;
  }
}
