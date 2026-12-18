/**
 * 远程桌面官方文档横幅（页面顶部、风险 Alert 下方，醒目）。
 *
 * 一键快捷配置覆盖不了的场景（RHEL / Wayland / 自定义 guacd / 离线环境）都需要
 * 手动配置，这里给一个醒目的入口直达官方文档的远程桌面章节。
 */

import { Button, Card } from "antd";
import { BookOutlined, LinkOutlined } from "@ant-design/icons";

/** 官方文档：远程桌面章节 */
const DOCS_URL = "https://docs.gopanel.liumou.site/#/docs/guide/desktop";

export default function DocsBanner() {
  return (
    <Card variant="borderless" className="desktop-docs-banner">
      <div className="desktop-docs-banner-inner">
        <div className="desktop-docs-banner-icon">
          <BookOutlined />
        </div>
        <div className="desktop-docs-banner-text">
          <div className="desktop-docs-banner-title">
            需要手动配置或排查依赖？
          </div>
          <div className="desktop-docs-banner-sub">
            Debian / Ubuntu / RHEL 的完整安装步骤、guacd 版本要求与 Wayland
            说明都在官方文档里。
          </div>
        </div>
        <Button
          type="primary"
          size="large"
          className="desktop-docs-banner-btn"
          icon={<LinkOutlined />}
          href={DOCS_URL}
          target="_blank"
          rel="noreferrer noopener"
        >
          查看官方配置文档
        </Button>
      </div>
    </Card>
  );
}
