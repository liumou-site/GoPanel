/**
 * 统一异常上报
 *
 * 原则：
 * - 提示文案一律取自后端返回的 message（或浏览器/事件等原始来源），前端不硬编码
 * - 控制台始终输出完整错误详情（错误对象、堆栈、上下文）便于排查
 * - 返回值用于 UI 提示（message.error 等）
 */
export function reportError(err: unknown, action?: string): string {
  const prefix = action ? `[GoPanel] ${action}` : "[GoPanel] 异常";
  if (err instanceof Error) {
    console.error(prefix, err, { message: err.message, stack: err.stack });
    return err.message;
  }
  if (typeof err === "string") {
    console.error(prefix, err);
    return err;
  }
  try {
    console.error(prefix, err, JSON.stringify(err));
  } catch {
    console.error(prefix, err);
  }
  return String(err);
}
