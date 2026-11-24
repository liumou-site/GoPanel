/**
 * 远程桌面管理页
 *
 * 与宿主机终端一致的三段式：先在登录态下自检环境 → 点「打开远程桌面」签发一次性票据
 * → 新标签页全屏连接。区别是桌面等价于「坐在物理机前」，风险更高，因此：
 * - 页面顶部常驻风险提示；
 * - 来源 IP 不在 [terminal] allow_ips 白名单时禁用按钮（后端同样会拒绝签发）；
 * - 依赖缺失时展示可执行安装命令，而不是静默失败。
 */
import { useMemo, useState } from "react";
import { Alert, Button, Card, Space, Tag, Tooltip, message } from "antd";
import {
  DesktopOutlined,
  ReloadOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  SlidersOutlined,
} from "@ant-design/icons";
import PageTitle from "@/components/PageTitle";
import { createDesktopTicket } from "@/api/desktop";
import { useDesktop } from "@/hooks/useDesktop";
import { reportError } from "@/utils/error";
import TerminalAccessAlert from "@/views/SSH/TerminalAccessAlert";
import StatusCards from "./StatusCards";
import SetupHints from "./SetupHints";
import DocsBanner from "./DocsBanner";
import QuickSetupModal from "./QuickSetupModal";
import ConnectionConfigModal from "./ConnectionConfigModal";
import "./desktop.css";

export default function DesktopManager() {
  const { status, access, loading, load } = useDesktop();
  const [opening, setOpening] = useState(false);
  const [quickOpen, setQuickOpen] = useState(false);
  const [configOpen, setConfigOpen] = useState(false);

  /** 按钮不可用原因（null 表示可点击） */
  const blockedReason = useMemo(() => {
    if (!status) return "正在检测宿主机环境…";
    if (!status.enabled)
      return "远程桌面已在配置中关闭（[desktop] enabled = false）";
    if (!status.available)
      return status.reason || "宿主机环境不满足远程桌面条件";
    if (access && !access.allowed)
      return access.reason || "当前来源 IP 不在终端白名单内";
    return null;
  }, [status, access]);

  /** 签发一次性票据并在新标签页打开全屏桌面 */
  const openDesktop = () => {
    setOpening(true);
    createDesktopTicket()
      .then((ticket) => {
        const base = import.meta.env.BASE_URL || "/";
        const url = `${window.location.origin}${base}#/desktop/terminal?ticket=${encodeURIComponent(
          ticket.ticket,
        )}`;
        window.open(url, "_blank", "noopener");
        message.success("已签发票据（60 秒内有效），远程桌面在新标签页打开");
      })
      .catch((err) => {
        message.error(reportError(err, "发起远程桌面连接失败"));
      })
      .finally(() => setOpening(false));
  };

  const display = status?.display || ":0";
  const sessionText =
    status?.session_type === "wayland"
      ? "Wayland 会话（需自建采集端）"
      : status?.session_type === "x11"
        ? "X11 会话"
        : "未检测到会话";

  /** guacd 视角的采集地址（容器化 guacd 与面板不在同一 netns 时与 vnc_addr 不同） */
  const guacdViewAddr = status?.vnc_addr_for_guacd || status?.vnc_addr || "-";
  const crossNetns = Boolean(
    status?.vnc_addr_for_guacd && status.vnc_addr_for_guacd !== status.vnc_addr,
  );

  /** 采集链路说明：Wayland 的画面由合成器持有，面板不能代为拉起采集端 */
  const captureText =
    status?.session_type === "wayland"
      ? "采集链路：wayvnc / krfb 等会话内采集端（自行启动、面板只复用）→ guacd（协议转换）→ 面板 WebSocket 协议桥。"
      : "采集链路：x11vnc（仅本机监听，随机口令）→ guacd（协议转换）→ 面板 WebSocket 协议桥。首次连接时若 VNC 尚未运行，面板会在 1 秒内自动拉起，并在面板退出时回收。" +
        (crossNetns
          ? " guacd 与面板不在同一网络命名空间（容器部署），它只能连到「网关视角采集」那个地址。"
          : " guacd 若跑在 docker 容器里，容器内的 127.0.0.1 指向容器自身：请改用 --network host，或设置 [desktop] vnc_addr_for_guacd。");

  return (
    <div className="desktop-page">
      <PageTitle
        title="远程桌面"
        subTitle="把宿主机已运行的图形桌面转发到浏览器，支持键鼠控制与文本剪贴板"
        extra={
          <Space>
            <Tag
              color={status?.available ? "success" : "warning"}
              bordered={false}
            >
              {sessionText}
            </Tag>
            <Button icon={<ReloadOutlined />} loading={loading} onClick={load}>
              重新检测
            </Button>
          </Space>
        }
      />

      <Alert
        type="warning"
        showIcon
        className="desktop-alert"
        title="远程桌面等价于坐在宿主机前操作"
        description="进入桌面后可执行该图形会话内的一切操作（含打开终端）。准入沿用宿主终端白名单，来源 IP 不在名单内时既不能签发票据也不能建立连接；连接建立与断开均记录审计日志。"
      />

      <DocsBanner />

      <Card className="desktop-hero" variant="borderless">
        <div className="desktop-hero-glow" aria-hidden />
        <div className="desktop-hero-content">
          <div className="desktop-hero-icon">
            <DesktopOutlined />
          </div>
          <div className="desktop-hero-text">
            <div className="desktop-hero-title">宿主机桌面 {display}</div>
            <div className="desktop-hero-desc">{captureText}</div>
            <div className="desktop-hero-meta">
              <span>网关 {status?.guacd_addr || "-"}</span>
              <span>采集 {status?.vnc_addr || "-"}</span>
              <span>网关视角采集 {guacdViewAddr}</span>
              <span>票据有效期 60 秒 · 单次使用</span>
            </div>
          </div>
        </div>
        <div className="desktop-hero-action">
          <Button
            size="large"
            icon={<SlidersOutlined />}
            onClick={() => setConfigOpen(true)}
          >
            连接参数
          </Button>
          <Button
            size="large"
            icon={<SettingOutlined />}
            onClick={() => setQuickOpen(true)}
            className="desktop-quick-button"
          >
            快捷配置
          </Button>
          <Tooltip title={blockedReason || ""}>
            <Button
              type="primary"
              size="large"
              icon={<DesktopOutlined />}
              loading={opening}
              disabled={Boolean(blockedReason)}
              onClick={openDesktop}
              className="desktop-open-button"
            >
              打开远程桌面
            </Button>
          </Tooltip>
          <div className="desktop-hero-tip">
            {blockedReason ? (
              <span className="desktop-hero-blocked">{blockedReason}</span>
            ) : (
              <span>在新标签页全屏打开，关闭标签页即断开</span>
            )}
          </div>
        </div>
      </Card>

      <StatusCards checks={status?.checks ?? []} loading={loading} />

      <SetupHints checks={status?.checks ?? []} />

      <div className="desktop-access">
        <Space align="center" size={6} className="desktop-access-title">
          <SafetyCertificateOutlined />
          <span>访问准入（与宿主机终端共用 [terminal] allow_ips）</span>
        </Space>
        <TerminalAccessAlert feature="远程桌面" />
      </div>

      <QuickSetupModal
        open={quickOpen}
        onClose={() => setQuickOpen(false)}
        onDone={load}
      />
      <ConnectionConfigModal
        open={configOpen}
        onClose={() => setConfigOpen(false)}
        onSaved={load}
      />
    </div>
  );
}
