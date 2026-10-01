/**
 * 跨环境复制到剪贴板
 *
 * 背景：`navigator.clipboard` 仅在「安全上下文」（HTTPS 或 localhost）可用；
 * 当用户通过 HTTP + IP:端口 直接访问面板时，`navigator.clipboard` 为 undefined，
 * 直接访问 `.writeText` 会抛 `Cannot read properties of undefined (reading 'writeText')`。
 *
 * 策略：优先使用异步 Clipboard API；不可用或被拒绝时，降级到
 * 「临时 textarea + document.execCommand('copy')」方案，保证 HTTP 环境也能复制。
 */

/** 降级方案：通过临时 textarea 选中并 execCommand 复制 */
function legacyCopy(text: string): boolean {
  const textarea = document.createElement("textarea");
  textarea.value = text;
  // 不影响页面布局，且必须可聚焦才能选中
  textarea.setAttribute("readonly", "");
  textarea.style.position = "fixed";
  textarea.style.top = "-9999px";
  textarea.style.left = "-9999px";
  textarea.style.opacity = "0";
  document.body.appendChild(textarea);

  // 保留原有选区，复制后还原，避免打断用户正在输入的内容
  const selection = document.getSelection();
  const previousRange =
    selection && selection.rangeCount > 0 ? selection.getRangeAt(0) : null;

  try {
    textarea.select();
    textarea.setSelectionRange(0, text.length);
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    document.body.removeChild(textarea);
    if (previousRange && selection) {
      selection.removeAllRanges();
      selection.addRange(previousRange);
    }
  }
}

/**
 * 复制文本到剪贴板，返回是否成功。
 *
 * 成功时走 Clipboard API 或 execCommand 均视为成功；两者都不可用（极旧浏览器）返回 false。
 */
export async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  // 安全上下文且 Clipboard API 可用：优先异步方案
  if (
    typeof navigator !== "undefined" &&
    navigator.clipboard &&
    typeof navigator.clipboard.writeText === "function"
  ) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // 写入被拒绝（权限/焦点）时继续走降级方案
    }
  }
  // 非安全上下文（HTTP）或 Clipboard API 失败：降级到临时 textarea 方案。
  // 该方案在绝大多数浏览器可用；极端不可用时 legacyCopy 内部捕获异常并返回 false。
  if (typeof document !== "undefined") {
    return legacyCopy(text);
  }
  return false;
}
