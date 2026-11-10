/**
 * 全局悬浮 AI 运维助手：右下角按钮唤起抽屉，内含「对话 / 配置」两个视图。
 *
 * 组件挂在 AppLayout 末尾、位于 Outlet 外层，切换受管节点不会重挂、会话不丢；
 * 登录页不经过 AppLayout，天然不显示助手入口。
 */
import { useState } from "react";
import { Badge, Button, Drawer, Segmented, Tooltip, Typography } from "antd";
import {
  MessageOutlined,
  RobotOutlined,
  SettingOutlined,
} from "@ant-design/icons";
import ChatPanel from "./ChatPanel";
import ConfigPanel from "./ConfigPanel";
import { useAiBinding } from "./useAiBinding";
import { useAiAssistant } from "./useAiAssistant";
import "./styles.css";
import "./styles-chat.css";
import "./styles-form.css";

const { Text } = Typography;

type ViewKey = "chat" | "config";

export default function AiAssistant() {
  const [open, setOpen] = useState(false);
  const [view, setView] = useState<ViewKey>("chat");
  const config = useAiBinding();
  const chat = useAiAssistant(config.activeId);
  const active = config.active;

  return (
    <>
      <Tooltip title="AI 运维助手" placement="left">
        <button
          type="button"
          className="ai-fab"
          onClick={() => setOpen(true)}
          aria-label="打开 AI 运维助手"
        >
          <RobotOutlined />
          <Badge
            count={chat.pendingCount}
            size="small"
            offset={[2, -2]}
            className="ai-fab-badge"
          />
        </button>
      </Tooltip>

      <Drawer
        open={open}
        onClose={() => setOpen(false)}
        placement="right"
        size={460}
        className="ai-drawer"
        rootClassName="ai-drawer-root"
        mask={{ enabled: true, blur: true, closable: true }}
        title={
          <div className="ai-drawer-title">
            <span className="ai-drawer-logo">
              <RobotOutlined />
            </span>
            <span className="ai-drawer-title-text">
              <span className="ai-drawer-title-main">AI 运维助手</span>
              <Text type="secondary" className="ai-drawer-title-sub">
                {active
                  ? `${active.name} · ${active.model}`
                  : "尚未配置 AI 服务"}
              </Text>
            </span>
            <span
              className={`ai-status-dot ${active ? "is-online" : "is-offline"}`}
            />
          </div>
        }
        extra={
          <Button
            type="text"
            size="small"
            onClick={() => {
              chat.clear();
              setView("chat");
            }}
          >
            清空会话
          </Button>
        }
      >
        <div className="ai-drawer-inner">
          <div className="ai-view-switch">
            <Segmented<ViewKey>
              block
              value={view}
              onChange={setView}
              options={[
                { label: "对话", value: "chat", icon: <MessageOutlined /> },
                { label: "配置", value: "config", icon: <SettingOutlined /> },
              ]}
            />
          </div>
          {view === "chat" ? (
            <ChatPanel
              chat={chat}
              configured={!!active}
              onOpenConfig={() => setView("config")}
            />
          ) : (
            <ConfigPanel config={config} />
          )}
        </div>
      </Drawer>
    </>
  );
}
