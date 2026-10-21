/**
 * 远程桌面环境状态卡片
 *
 * 五项检查来自后端 /desktop/status：运行环境 / 桌面会话 / 屏幕采集 / 远程桌面网关 / 画面链路。
 * 颜色语义：ok 绿（可用）、warn 橙（未验证或可自动补齐，如 x11vnc 待面板拉起）、fail 红（阻断）。
 *
 * 「画面链路」是唯一做真实握手的判据：前四项只看宿主视角（端口 / socket / 版本），
 * guacd 在容器里时它们可以全绿而画面永远出不来。
 */
import { Card, Skeleton } from "antd";
import {
  CheckCircleFilled,
  CloseCircleFilled,
  ExclamationCircleFilled,
} from "@ant-design/icons";
import type {
  DesktopCheck,
  DesktopCheckStatus,
} from "@/types/desktop/response";
import "./status-cards.css";

/** 状态图标与配色 */
const STATUS_META: Record<
  DesktopCheckStatus,
  { color: string; label: string; icon: React.ReactNode }
> = {
  ok: {
    color: "#22c55e",
    label: "正常",
    icon: <CheckCircleFilled style={{ color: "#22c55e" }} />,
  },
  warn: {
    color: "#f59e0b",
    label: "待补齐",
    icon: <ExclamationCircleFilled style={{ color: "#f59e0b" }} />,
  },
  fail: {
    color: "#ef4444",
    label: "不可用",
    icon: <CloseCircleFilled style={{ color: "#ef4444" }} />,
  },
};

export default function StatusCards({
  checks,
  loading,
}: {
  /** 后端返回的自检项 */
  checks: DesktopCheck[];
  /** 是否正在检测 */
  loading: boolean;
}) {
  if (loading && !checks.length) {
    return (
      <Card className="desktop-checks-card">
        <Skeleton active paragraph={{ rows: 2 }} />
      </Card>
    );
  }

  return (
    <div className="desktop-checks">
      {checks.map((check) => {
        const meta = STATUS_META[check.status] ?? STATUS_META.fail;
        return (
          <div className="desktop-check" key={check.key}>
            <div className="desktop-check-head">
              <span className="desktop-check-icon">{meta.icon}</span>
              <span className="desktop-check-label">{check.label}</span>
              <span
                className="desktop-check-status"
                style={{ color: meta.color }}
              >
                {meta.label}
              </span>
            </div>
            <div className="desktop-check-message">{check.message}</div>
            {check.hint ? (
              <div className="desktop-check-hint">修复：{check.hint}</div>
            ) : null}
          </div>
        );
      })}
    </div>
  );
}
