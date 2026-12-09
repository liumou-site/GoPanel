/** 单条消息气泡：用户右对齐实心、助手左对齐玻璃卡，命令卡片内嵌于助手消息 */
import { memo } from "react";
import MarkdownView from "./MarkdownView";
import CommandApprovalCard from "./CommandApprovalCard";
import type { AiMessage } from "./useAiAssistant";

interface Props {
  message: AiMessage;
  /** 是否有对话正在进行（命令卡片「继续分析」按钮的禁用条件） */
  sending: boolean;
  onApprove: (approvalId: string) => Promise<void>;
  onIgnore: (approvalId: string) => void;
  onSend: (text: string) => Promise<void>;
}

/**
 * memo：流式回答时只有正在输出的那条消息变化，其余历史消息不应重渲染
 * （Markdown 解析 + 命令卡片都是纯渲染，重跑一次纯属浪费）。
 * 注意只接收稳定引用（回调 + 布尔 + 消息对象），不要传整个 chat 状态对象。
 */
function MessageItem({ message, sending, onApprove, onIgnore, onSend }: Props) {
  return (
    <div className={`ai-message ai-message-${message.role}`}>
      <div className="ai-bubble">
        {message.content ? (
          <MarkdownView text={message.content} />
        ) : (
          <span className="ai-thinking">正在思考…</span>
        )}
        {message.streaming && <span className="ai-cursor" />}
      </div>
      {message.commands.length > 0 && (
        <div className="ai-commands">
          {message.commands.map((cmd) => (
            <CommandApprovalCard
              key={cmd.suggestion.approval_id}
              state={cmd}
              sending={sending}
              onApprove={onApprove}
              onIgnore={onIgnore}
              onSend={onSend}
            />
          ))}
        </div>
      )}
    </div>
  );
}

export default memo(MessageItem);
