/** 单条消息气泡：用户右对齐实心、助手左对齐玻璃卡，命令卡片内嵌于助手消息 */
import MarkdownView from "./MarkdownView";
import CommandApprovalCard from "./CommandApprovalCard";
import type { AiAssistantState, AiMessage } from "./useAiAssistant";

interface Props {
  message: AiMessage;
  chat: AiAssistantState;
}

export default function MessageItem({ message, chat }: Props) {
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
              chat={chat}
            />
          ))}
        </div>
      )}
    </div>
  );
}
