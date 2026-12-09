/** 对话视图：消息流、上下文附加条、输入栏与发送/停止控制 */
import { useEffect, useRef, useState } from "react";
import { Button, Empty, Input } from "antd";
import {
  PauseOutlined,
  RobotOutlined,
  SendOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import MessageItem from "./MessageItem";
import ContextPicker from "./ContextPicker";
import type { AiAssistantState } from "./useAiAssistant";

interface Props {
  chat: AiAssistantState;
  configured: boolean;
  onOpenConfig: () => void;
}

export default function ChatPanel({ chat, configured, onOpenConfig }: Props) {
  const [input, setInput] = useState("");
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const element = listRef.current;
    if (element) element.scrollTop = element.scrollHeight;
  }, [chat.messages]);

  const doSend = async () => {
    const text = input.trim();
    if (!text || chat.sending || !configured) return;
    setInput("");
    await chat.send(text);
  };

  return (
    <div className="ai-chat-panel">
      <div className="ai-message-list" ref={listRef}>
        {!configured && (
          <div className="ai-empty">
            <Empty description="尚未配置 AI 服务">
              <Button
                type="primary"
                icon={<SettingOutlined />}
                onClick={onOpenConfig}
              >
                前往配置
              </Button>
            </Empty>
          </div>
        )}
        {configured && chat.messages.length === 0 && (
          <div className="ai-welcome">
            <span className="ai-welcome-icon">
              <RobotOutlined />
            </span>
            <h3>你好，我是 GoPanel 运维助手</h3>
            <p>
              可以让我分析面板状态、日志或终端输出，也可以直接描述你遇到的问题。
            </p>
            <p>
              每轮对话会自动附带面板只读概览（资源统计、异常明细、站点清单）与
              当前页面，无需重复描述环境。
            </p>
            <p className="ai-welcome-hint">
              我给出的命令不会自动执行，需要你逐条审批后才会运行。
            </p>
          </div>
        )}
        {chat.messages.map((item) => (
          <MessageItem
            key={item.id}
            message={item}
            sending={chat.sending}
            onApprove={chat.approve}
            onIgnore={chat.ignore}
            onSend={chat.send}
          />
        ))}
      </div>
      <ContextPicker
        contexts={chat.contexts}
        autoContext={chat.autoContext}
        onAdd={chat.addContext}
        onRemove={chat.removeContext}
        onToggleAuto={chat.setAutoContext}
      />
      <div className="ai-input-bar">
        <Input.TextArea
          value={input}
          onChange={(event) => setInput(event.target.value)}
          onPressEnter={(event) => {
            if (!event.shiftKey) {
              event.preventDefault();
              void doSend();
            }
          }}
          placeholder={
            configured
              ? "描述你遇到的问题，或让助手分析服务器状态…"
              : "请先在「配置」中填写 API Key"
          }
          autoSize={{ minRows: 2, maxRows: 5 }}
          disabled={!configured || chat.sending}
        />
        <div className="ai-input-actions">
          <span>Enter 发送 · Shift+Enter 换行</span>
          {chat.sending ? (
            <Button danger icon={<PauseOutlined />} onClick={chat.stop}>
              停止
            </Button>
          ) : (
            <Button
              type="primary"
              icon={<SendOutlined />}
              disabled={!configured || !input.trim()}
              onClick={() => void doSend()}
            >
              发送
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
