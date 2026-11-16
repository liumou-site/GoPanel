/**
 * 依赖缺失指引卡：仅在自检存在 fail 项时展示。
 *
 * 现在面板内置「快捷配置」可一键完成（Debian/Ubuntu），这里保留手动命令作为兜底，
 * 并在页脚给出官方文档入口，覆盖 RHEL / Wayland / 离线等一键配置覆盖不了的场景。
 */

import { useNavigate } from "react-router-dom";
import { Alert, Button, Card, Space, Typography } from "antd";
import { CopyOutlined, ShopOutlined, WarningOutlined } from "@ant-design/icons";
import type { DesktopCheck } from "@/types/desktop/response";
import { copyToClipboard } from "@/utils/clipboard";

const { Link } = Typography;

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

/** 应用商店 guacd 应用的安装页地址 */
const STORE_PATH = "/manager/store";

/** 官方文档：远程桌面章节 */
const DOCS_URL = "https://docs.gopanel.liumou.site/guide/desktop";

interface Props {
  /** 自检检查项（用于筛选未通过项） */
  checks: DesktopCheck[];
}

export default function SetupHints({ checks }: Props) {
  const navigate = useNavigate();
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
            面板内置「快捷配置」可一键完成（Debian /
            Ubuntu）。如需手动安装，可复制下方命令在宿主机执行（需
            root），完成后点右上角「重新检测」；其它发行版或离线环境请参考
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
      </Space>
    </Card>
  );
}
