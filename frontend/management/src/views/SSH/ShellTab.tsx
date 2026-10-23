/**
 * 宿主机终端标签页
 *
 * 面板进程直接 fork PTY 运行本机 Shell，经 WebSocket 桥接到前端 xterm：
 * 全程不经过 SSH 服务，sshd 停止/关闭甚至未安装时依然可用
 * （需要面板以 root 权限运行在宿主机上）。
 *
 * 准入有两条并列通道（命中任一即可打开终端）：
 * - 来源 IP 在 [terminal] allow_ips 白名单内（配置文件，shell 修改）；
 * - 宿主机终端安全码校验通过（后台设置，本次登录会话 30 分钟内免重复输入）。
 */
import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Input,
  Modal,
  Space,
  Typography,
  message,
} from "antd";
import { CodeOutlined, LockOutlined } from "@ant-design/icons";
import {
  createHostTerminalTicket,
  fetchTerminalAccess,
  fetchTerminalSecurity,
  verifyTerminalSecurity,
} from "@/api/ssh_terminal";
import type {
  SSHTerminalAccess,
  SSHTerminalSecurity,
} from "@/types/ssh/terminal";
import { reportError } from "@/utils/error";
import TerminalAccessAlert from "./TerminalAccessAlert";
import TerminalSecurityCard from "./TerminalSecurityCard";

export default function ShellTab() {
  const [connecting, setConnecting] = useState(false);
  const [access, setAccess] = useState<SSHTerminalAccess | null>(null);
  const [security, setSecurity] = useState<SSHTerminalSecurity | null>(null);
  const [codeOpen, setCodeOpen] = useState(false);
  const [code, setCode] = useState("");
  const [verifying, setVerifying] = useState(false);

  /** 拉取准入状态（白名单 + 安全码），任何一项失败都降级为「按白名单判断」 */
  const loadState = useCallback(async () => {
    const [accessRes, securityRes] = await Promise.allSettled([
      fetchTerminalAccess(),
      fetchTerminalSecurity(),
    ]);
    if (accessRes.status === "fulfilled") setAccess(accessRes.value);
    if (securityRes.status === "fulfilled") setSecurity(securityRes.value);
  }, []);

  useEffect(() => {
    loadState();
  }, [loadState]);

  /** 凭票据打开新标签页（安全码可选：已通过校验的会话不必重复提交） */
  const openWithTicket = async (securityCode?: string) => {
    setConnecting(true);
    try {
      const ticket = await createHostTerminalTicket(securityCode);
      const base = import.meta.env.BASE_URL || "/";
      const url = `${location.origin}${base}#/ssh/terminal?ticket=${encodeURIComponent(ticket.ticket)}`;
      window.open(url, "_blank", "noopener");
      setCodeOpen(false);
      setCode("");
      loadState();
    } catch (e) {
      message.error(reportError(e, "发起终端连接失败"));
    } finally {
      setConnecting(false);
    }
  };

  /** 发起终端连接：白名单命中直接开；否则走安全码通道 */
  const openTerminal = () => {
    if (access?.allowed || !access) {
      openWithTicket();
      return;
    }
    if (security?.has_code) {
      setCodeOpen(true);
      return;
    }
    message.warning(
      access.reason || "当前来源不可访问宿主机终端，请先在白名单内或设置安全码",
    );
  };

  /** 校验安全码 → 通过后立即签票打开（本会话 30 分钟内免再输） */
  const submitCode = async () => {
    if (code.trim().length < 4) {
      message.warning("请输入安全码（4-64 位）");
      return;
    }
    setVerifying(true);
    try {
      await verifyTerminalSecurity(code.trim());
      await openWithTicket(code.trim());
    } catch (e) {
      message.error(reportError(e, "安全码校验失败"));
    } finally {
      setVerifying(false);
    }
  };

  const needsCode = !!access && !access.allowed && !!security?.has_code;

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
      <TerminalSecurityCard
        security={security}
        ipAllowed={!!access?.ip_allowed}
        onChanged={loadState}
        style={{ marginBottom: 16 }}
      />
      <Space>
        <Button
          type="primary"
          icon={needsCode ? <LockOutlined /> : <CodeOutlined />}
          loading={connecting}
          onClick={openTerminal}
        >
          {needsCode ? "输入安全码打开终端" : "打开宿主机终端"}
        </Button>
        <Typography.Text type="secondary">
          将在新标签页全屏打开（60 秒内有效连接票据）
        </Typography.Text>
      </Space>

      <Modal
        open={codeOpen}
        title="输入宿主机终端安全码"
        okText="校验并打开"
        cancelText="取消"
        confirmLoading={verifying}
        onOk={submitCode}
        onCancel={() => {
          setCodeOpen(false);
          setCode("");
        }}
        destroyOnHidden
      >
        <Typography.Paragraph type="secondary">
          当前来源不在终端白名单内。输入安全码通过校验后即可打开终端，
          本次登录会话 30 分钟内免重复输入。
        </Typography.Paragraph>
        <Input.Password
          value={code}
          onChange={(e) => setCode(e.target.value)}
          onPressEnter={submitCode}
          placeholder="宿主机终端安全码（4-64 位）"
          autoComplete="off"
          autoFocus
        />
      </Modal>
    </Card>
  );
}
