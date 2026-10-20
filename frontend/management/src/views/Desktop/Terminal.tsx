/**
 * 远程桌面全屏页
 *
 * 与宿主机终端全屏页（views/SSH/Terminal.tsx）同构：hash 路由携带一次性票据，
 * 由 useGuacamole 完成建连、键鼠映射、画布自适应与剪贴板同步。
 * 页面本身不承担鉴权：票据一次性 + 60 秒有效 + 来源 IP 白名单由服务端保证。
 */
import { useRef, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Button, Modal, Space, Switch, Typography, message } from "antd";
import {
  ArrowLeftOutlined,
  DownloadOutlined,
  FullscreenOutlined,
  SnippetsOutlined,
} from "@ant-design/icons";
import { useGuacamole } from "./useGuacamole";
import "./desktop-terminal.css";

/** 连接状态与文案/配色 */
const STATE_TEXT: Record<string, { label: string; className: string }> = {
  connecting: { label: "正在建立通道…", className: "state-connecting" },
  connected: { label: "已连接", className: "state-connected" },
  closed: { label: "已断开", className: "state-closed" },
  error: { label: "连接失败", className: "state-error" },
};

export default function DesktopTerminal() {
  const [searchParams] = useSearchParams();
  const ticket = searchParams.get("ticket") || "";
  const containerRef = useRef<HTMLDivElement | null>(null);
  const session = useGuacamole({ ticket, containerRef });

  const [clipboardOpen, setClipboardOpen] = useState(false);
  const [clipboardText, setClipboardText] = useState("");

  const stateMeta = STATE_TEXT[session.state] ?? STATE_TEXT.connecting;

  /** 读取本机剪贴板填入输入框（需安全上下文与用户授权，失败时提示手动粘贴） */
  const readLocalClipboard = () => {
    if (!navigator.clipboard?.readText) {
      message.warning("当前浏览器不支持读取剪贴板，请直接粘贴");
      return;
    }
    navigator.clipboard
      .readText()
      .then((text) => setClipboardText(text))
      .catch((err) => {
        console.error("[GoPanel] 读取剪贴板失败", err);
        message.warning("读取剪贴板被拒绝，请手动粘贴");
      });
  };

  /** 发送文本到远端会话剪贴板 */
  const submitClipboard = () => {
    if (!clipboardText.trim()) {
      message.warning("请先输入要发送的文本");
      return;
    }
    if (!session.sendClipboard(clipboardText)) {
      message.error("发送失败：连接尚未就绪或剪贴板同步已关闭");
      return;
    }
    message.success("已发送到远端剪贴板（远端按 Ctrl+V 粘贴）");
    setClipboardOpen(false);
    setClipboardText("");
  };

  /** 整页全屏（沉浸式操作宿主机桌面） */
  const toggleFullscreen = () => {
    if (document.fullscreenElement) {
      document
        .exitFullscreen()
        .catch((err) => console.error("[GoPanel] 退出全屏失败", err));
      return;
    }
    document.documentElement.requestFullscreen().catch((err) => {
      console.error("[GoPanel] 进入全屏失败", err);
      message.warning("浏览器拒绝了全屏请求");
    });
  };

  /** 手动复制远端暂存的剪贴板文本 */
  const copyPending = () => {
    navigator.clipboard
      ?.writeText(session.pendingClipboard)
      .then(() => {
        message.success("已复制到本机剪贴板");
        session.clearPendingClipboard();
      })
      .catch((err) => {
        console.error("[GoPanel] 复制失败", err);
        message.warning("复制失败，请手动选中复制");
      });
  };

  return (
    <div className="desktop-terminal-page">
      <header className="desktop-terminal-bar">
        <div className="desktop-terminal-title">
          <span>宿主机远程桌面</span>
          <span className={`desktop-terminal-state ${stateMeta.className}`}>
            {stateMeta.label}
          </span>
        </div>
        <Space size={10} wrap>
          <span className="desktop-terminal-switch">
            <Switch
              size="small"
              checked={session.clipboardEnabled}
              onChange={session.toggleClipboard}
            />
            剪贴板同步
          </span>
          <Button
            size="small"
            icon={<SnippetsOutlined />}
            onClick={() => setClipboardOpen(true)}
          >
            发送剪贴板
          </Button>
          <Button
            size="small"
            icon={<FullscreenOutlined />}
            onClick={toggleFullscreen}
          >
            全屏
          </Button>
          <Link to="/manager/desktop" className="desktop-terminal-back">
            <ArrowLeftOutlined /> 返回远程桌面
          </Link>
        </Space>
      </header>

      {session.state === "error" ? (
        <div className="desktop-terminal-error">
          <Typography.Title
            level={4}
            style={{ color: "#fca5a5", marginBottom: 8 }}
          >
            无法建立远程桌面会话
          </Typography.Title>
          <Typography.Paragraph style={{ color: "#cbd5e1", marginBottom: 16 }}>
            {session.errorMsg}
          </Typography.Paragraph>
          <Space>
            <Button type="primary" href="#/manager/desktop">
              返回管理页重新发起
            </Button>
          </Space>
        </div>
      ) : (
        <div ref={containerRef} className="desktop-terminal-body" />
      )}

      {session.pendingClipboard ? (
        <div className="desktop-clipboard-banner">
          <span>远端剪贴板有新内容（浏览器未能自动写入）</span>
          <Button
            size="small"
            type="link"
            icon={<DownloadOutlined />}
            onClick={copyPending}
          >
            复制到本机
          </Button>
        </div>
      ) : null}

      <Modal
        title="发送剪贴板到远端"
        open={clipboardOpen}
        onCancel={() => setClipboardOpen(false)}
        onOk={submitClipboard}
        okText="发送到远端"
        cancelText="取消"
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">
          文本会写入远端会话剪贴板，在宿主机桌面内按 Ctrl+V 粘贴。
        </Typography.Paragraph>
        <textarea
          className="desktop-clipboard-input"
          rows={6}
          value={clipboardText}
          onChange={(event) => setClipboardText(event.target.value)}
          placeholder="粘贴或输入要发送的文本"
        />
        <Button
          type="link"
          size="small"
          onClick={readLocalClipboard}
          style={{ paddingLeft: 0 }}
        >
          读取本机剪贴板
        </Button>
      </Modal>
    </div>
  );
}
