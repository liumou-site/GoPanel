/**
 * 统一异常上报
 *
 * 原则：
 * - 提示文案一律取自后端返回的 message（或浏览器/事件等原始错误信息），
 *   前端不生成「操作失败」「内部错误」这类模糊兜底文案；
 * - 控制台始终输出完整错误详情（错误对象、堆栈、上下文）便于排查；
 * - 返回值用于 UI 提示（message.error 等）。
 */

/** 从任意异常对象提取可展示的真实错误文本。 */
export function extractErrorMessage(err: unknown): string {
  if (err instanceof Error) {
    const text = err.message.trim();
    if (text) return text;
    return err.name || String(err);
  }
  if (typeof err === "string") return err.trim();
  if (err && typeof err === "object") {
    const obj = err as Record<string, unknown>;
    for (const key of ["message", "msg", "error", "detail"]) {
      const value = obj[key];
      if (typeof value === "string" && value.trim()) return value.trim();
    }
    try {
      const text = JSON.stringify(err);
      if (text && text !== "{}") return text;
    } catch {
      // 非可序列化对象继续回退到 String
    }
  }
  return String(err ?? "");
}

/**
 * 后台任务失败原因：优先后端 error_msg / result；
 * 后端确实未提供文本时展示任务 ID 与状态，不编造模糊失败提示。
 */
export function taskFailureMessage(task: {
  id?: string;
  status?: string;
  error_msg?: string;
  result?: string;
}): string {
  const backend = (task.error_msg || "").trim();
  if (backend) return backend;
  const result = (task.result || "").trim();
  if (result) return result;
  const parts = ["任务状态：" + (task.status || "unknown")];
  if (task.id) parts.push("任务 ID：" + task.id);
  return parts.join("（") + (task.id ? "）" : "");
}

export function reportError(err: unknown, action?: string): string {
  const prefix = action ? `[GoPanel] ${action}` : "[GoPanel] 异常";
  if (err instanceof Error) {
    console.error(prefix, err, { message: err.message, stack: err.stack });
  } else if (typeof err === "string") {
    console.error(prefix, err);
  } else {
    try {
      console.error(prefix, err, JSON.stringify(err));
    } catch {
      console.error(prefix, err);
    }
  }
  return extractErrorMessage(err);
}
