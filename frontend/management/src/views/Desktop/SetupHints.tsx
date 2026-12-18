/**
 * 依赖缺失指引卡：仅在自检存在 fail 项时展示。
 *
 * 面板内置「快捷配置」可一键完成（多发行版自适应：直接执行内嵌适配脚本，
 * Debian / EL 系 / openSUSE / Arch 均可），这里保留 Debian/Ubuntu 手动命令
 * 作为兜底，并在页脚给出官方文档入口，覆盖 Wayland / 离线等场景。
 */

import { useNavigate } from "react-router-dom";
import { Alert, Button, Card, Space, Typography, message } from "antd";
import {
  CopyOutlined,
  DownloadOutlined,
  ShopOutlined,
  WarningOutlined,
} from "@ant-design/icons";
import type { DesktopCheck } from "@/types/desktop/response";
import { downloadDesktopSetupScript } from "@/api/desktop";
import { copyToClipboard } from "@/utils/clipboard";
import { reportError } from "@/utils/error";
import { downloadBlob } from "@/utils/format";

const { Link, Text } = Typography;

// 依赖安装命令（仅展示未通过的检查项对应命令）
const INSTALL_HINTS: Record<string, { title: string; cmd: string }> = {
  display: {
    title: "安装图形桌面",
    cmd: "# Debian / Ubuntu\napt-get update\napt-get install -y --no-install-recommends xorg lightdm xfce4 xfce4-terminal x11-xserver-utils\nsystemctl set-default graphical.target\nsystemctl enable --now lightdm",
  },
  vnc: {
    title: "安装 x11vnc",
    cmd: "apt-get install -y x11vnc",
  },
};

/** 由应用商店提供的组件：不出命令，引导跳转商店安装页（ident 为商店应用标识） */
const STORE_HINTS: Record<string, { title: string; ident: string }> = {
  guacd: { title: "安装 guacd（≥ 1.5.0）", ident: "guacd" },
};

/**
 * 多发行版适配脚本下载项：随面板二进制嵌入（scripts/embed.go），离线可用。
 * file 与后端 Content-Disposition / Release 附件名同源，前端直接给定即可。
 */
const SCRIPT_DOWNLOADS: {
  kind: "x11" | "wayland";
  title: string;
  file: string;
  desc: string;
}[] = [
  {
    kind: "x11",
    title: "X11 会话",
    file: "desktop-setup-x11.sh",
    desc: "Xorg + lightdm + XFCE4 + x11vnc，Debian / EL 系 / openSUSE / Arch 自适应",
  },
  {
    kind: "wayland",
    title: "Wayland 会话",
    file: "desktop-setup-wayland.sh",
    desc: "wlroots（labwc / sway）或 KDE 栈 + 会话内采集端（wayvnc / krfb）",
  },
];

/** 应用商店 guacd 应用的安装页地址 */
const STORE_PATH = "/manager/store";

/** 官方文档：远程桌面章节 */
const DOCS_URL = "https://docs.gopanel.liumou.site/#/docs/guide/desktop";

interface Props {
  /** 自检检查项（用于筛选未通过项） */
  checks: DesktopCheck[];
}

export default function SetupHints({ checks }: Props) {
  const navigate = useNavigate();

  /** 下载适配脚本原文（后端直出 text/x-shellscript 附件） */
  const handleDownload = async (kind: "x11" | "wayland", file: string) => {
    try {
      const blob = await downloadDesktopSetupScript(kind);
      downloadBlob(blob, file);
    } catch (err) {
      message.error(reportError(err, "下载适配脚本失败"));
    }
  };

  const missing = checks.filter((c) => c.status === "fail");
  if (missing.length === 0) return null;
  return (
    <Card className="setup-hints" variant="borderless">
      <Alert
        type="info"
        showIcon
        icon={<WarningOutlined />}
        title="依赖未就绪"
        description={
          <span>
            面板内置「快捷配置」可一键完成（多发行版自适应，自动执行内嵌适配脚本，Debian
            / EL 系 / openSUSE / Arch
            均可）。如需手动安装，可复制下方命令在宿主机执行（需 root，Debian /
            Ubuntu），完成后点右上角「重新检测」；Wayland
            会话或离线环境，可下载下方适配脚本（随面板二进制嵌入，拷到目标宿主机以
            root 执行，支持 --dry-run 预览），详见
            <Link href={DOCS_URL} target="_blank" rel="noreferrer noopener">
              官方文档
            </Link>
            。
          </span>
        }
      />
      <Space
        orientation="vertical"
        size={12}
        style={{ width: "100%", marginTop: 12 }}
      >
        {missing.map((c) => {
          const storeHint = STORE_HINTS[c.key];
          if (storeHint) {
            return (
              <div key={c.key} className="desktop-hint-item">
                <div className="desktop-hint-title">{storeHint.title}</div>
                <Space size={12}>
                  <span className="desktop-hint-cmd">
                    请前往「应用商店」安装 guacd
                    应用（容器化部署，宿主机端口默认 仅绑 127.0.0.1）
                  </span>
                  <Button
                    size="small"
                    type="primary"
                    icon={<ShopOutlined />}
                    onClick={() =>
                      navigate(`${STORE_PATH}?ident=${storeHint.ident}`)
                    }
                  >
                    前往安装
                  </Button>
                </Space>
              </div>
            );
          }
          const hint = INSTALL_HINTS[c.key];
          if (!hint) return null;
          return (
            <div key={c.key} className="desktop-hint-item">
              <div className="desktop-hint-title">{hint.title}</div>
              <div className="desktop-hint-box">
                <pre className="pm-mono desktop-hint-cmd">{hint.cmd}</pre>
                <Button
                  size="small"
                  icon={<CopyOutlined />}
                  className="desktop-hint-copy"
                  onClick={() => copyToClipboard(hint.cmd)}
                >
                  复制
                </Button>
              </div>
            </div>
          );
        })}
        <div className="desktop-hint-item">
          <div className="desktop-hint-title">
            多发行版 / Wayland 适配脚本（随面板嵌入，离线可用）
          </div>
          <Space size={12} wrap style={{ marginTop: 8 }}>
            {SCRIPT_DOWNLOADS.map((s) => (
              <Button
                key={s.kind}
                size="small"
                icon={<DownloadOutlined />}
                onClick={() => void handleDownload(s.kind, s.file)}
              >
                {`下载 ${s.title}脚本`}
              </Button>
            ))}
          </Space>
          <Text
            type="secondary"
            style={{ fontSize: 12, display: "block", marginTop: 6 }}
          >
            {SCRIPT_DOWNLOADS.map((s) => `${s.title}：${s.desc}`).join("；")}
            。脚本以 root 执行、幂等可重复，--dry-run 只打印将执行的命令。
          </Text>
        </div>
      </Space>
    </Card>
  );
}
