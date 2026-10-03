/**
 * 宿主机终端标签页
 *
 * 面板进程直接 fork PTY 运行本机 Shell，经 WebSocket 桥接到前端 xterm：
 * 全程不经过 SSH 服务，sshd 停止/关闭甚至未安装时依然可用
 * （需要面板以 root 权限运行在宿主机上）。
 */
import { useState } from "react";
import { Alert, Button, Card, Space, Typography, message } from "antd";
import { CodeOutlined } from "@ant-design/icons";
import { createHostTerminalTicket } from "@/api/ssh";
import { reportError } from "@/utils/error";
import TerminalAccessAlert from "./TerminalAccessAlert";

export default function ShellTab() {
  const [connecting, setConnecting] = useState(false);

  /** 发起终端连接（新标签页全屏，一次性票据鉴权） */
  const openTerminal = async () => {
    setConnecting(true);
    try {
      const ticket = await createHostTerminalTicket();
      const base = import.meta.env.BASE_URL || "/";
      const url = `${location.origin}${base}#/ssh/terminal?ticket=${encodeURIComponent(ticket.ticket)}`;
      window.open(url, "_blank", "noopener");
    } catch (e) {
      message.error(reportError(e, "发起终端连接失败"));
    } finally {
      setConnecting(false);
    }
  };

  return (
    <Card size="small" title="宿主机终端">
      <Alert
        type="info"
        showIcon
        style={{ marginBottom: 16 }}
        message="Web Shell 直接操作宿主机，不依赖 SSH 服务"
        description="终端由面板进程直接分派伪终端（PTY）运行本机 Shell，SSH 服务停止、关闭甚至未安装时均可使用；需要面板以 root 权限运行在宿主机上。终端以 root 身份执行，请谨慎操作。"
      />
      <TerminalAccessAlert style={{ marginBottom: 16 }} />
      <Space>
        <Button
          type="primary"
          icon={<CodeOutlined />}
          loading={connecting}
          onClick={openTerminal}
        >
          打开宿主机终端
        </Button>
        <Typography.Text type="secondary">
          将在新标签页全屏打开（60 秒内有效连接票据）
        </Typography.Text>
      </Space>
    </Card>
  );
}
