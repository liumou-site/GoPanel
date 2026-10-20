/**
 * 依赖缺失安装指引
 *
 * 面板不会自动安装系统包（与路由管理页的 iproute2 提示同口径），
 * 这里把失败项的 hint 转成可复制的命令块，管理员登录宿主机执行后点「重新检测」即可。
 */
import { Button, Card, Typography, message } from "antd";
import { CopyOutlined } from "@ant-design/icons";
import type { DesktopCheck } from "@/types/desktop/response";

export default function SetupHints({ checks }: { checks: DesktopCheck[] }) {
  const hints = checks.filter((check) => check.status === "fail" && check.hint);
  if (!hints.length) {
    return null;
  }

  /** 复制提示文案（命令可能来自 apt / dnf / docker 三种形态，统一按原文复制） */
  const copy = (text: string) => {
    if (!navigator.clipboard?.writeText) {
      message.warning("当前浏览器不支持自动复制，请手动选中复制");
      return;
    }
    navigator.clipboard
      .writeText(text)
      .then(() => message.success("已复制到剪贴板"))
      .catch((err) => {
        console.error("[GoPanel] 复制失败", err);
        message.warning("复制失败，请手动选中复制");
      });
  };

  return (
    <Card
      size="small"
      className="desktop-hints"
      title="依赖缺失，按提示在宿主机执行"
    >
      {hints.map((check) => (
        <div className="desktop-hint-item" key={check.key}>
          <Typography.Text strong>{check.label}</Typography.Text>
          <Typography.Paragraph type="secondary" style={{ marginBottom: 8 }}>
            {check.message}
          </Typography.Paragraph>
          <div className="desktop-hint-command">
            <code>{check.hint}</code>
            <Button
              type="text"
              size="small"
              icon={<CopyOutlined />}
              onClick={() => copy(check.hint || "")}
            >
              复制
            </Button>
          </div>
        </div>
      ))}
    </Card>
  );
}
