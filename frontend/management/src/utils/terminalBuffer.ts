/**
 * 终端输出环形缓冲（模块级，供终端组件与 AI 助手共享）
 *
 * 只保留最近若干行的纯文本：剥离 ANSI 转义与回车覆盖，避免把控制序列、
 * 整屏刷新的历史内容塞给模型。push 由终端 ws.onmessage 调用，O(1) 追加。
 */

const MAX_LINES = 200;
// 用 RegExp 构造而非字面量：ANSI 转义序列必然涉及控制字符，
// 写成字面量会被 no-control-regex 规则拦下，构造式表达同样的匹配语义。
const ESC = String.fromCharCode(27);
const BEL = String.fromCharCode(7);
const ANSI_PATTERN = new RegExp(
  `${ESC}\\[[0-?]*[ -/]*[@-~]|${ESC}\\][^${BEL}]*(?:${BEL}|${ESC}\\\\)`,
  "g",
);

let lines: string[] = [];
let pending = "";

/** 追加一段终端输出（string 或二进制帧） */
export function pushTerminalOutput(data: string | Uint8Array): void {
  const text = typeof data === "string" ? data : new TextDecoder().decode(data);
  if (!text) return;
  pending += text.replace(ANSI_PATTERN, "");
  const parts = pending.split("\n");
  pending = parts.pop() ?? "";
  for (const part of parts) {
    lines.push(lastCarriageSegment(part));
  }
  if (lines.length > MAX_LINES) {
    lines = lines.slice(lines.length - MAX_LINES);
  }
}

/** 取最近若干行的纯文本；没有任何输出时返回空串 */
export function getRecentTerminalOutput(maxLines = MAX_LINES): string {
  const count = Math.max(1, Math.min(maxLines, MAX_LINES));
  return lines.slice(-count).join("\n").trimEnd();
}

export function clearTerminalBuffer(): void {
  lines = [];
  pending = "";
}

/** 回车覆盖：只保留同一行最后一次输出的内容 */
function lastCarriageSegment(line: string): string {
  const segments = line.split("\r");
  return segments[segments.length - 1] ?? "";
}
