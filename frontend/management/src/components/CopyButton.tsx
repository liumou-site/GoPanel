/**
 * 快捷复制按钮：点击把目标文本复制到剪贴板，成功后短暂切换为「已复制」。
 *
 * 底层走 `copyToClipboard`：安全上下文（HTTPS / localhost）优先 Clipboard API，
 * HTTP（http://IP:端口）下自动降级到临时 textarea + execCommand，两种环境均可复制。
 *
 * 目标内容经 `getText` 点击时求值而非渲染时固化，编辑器草稿等内容变化也能拿到最新值。
 */
import { useEffect, useRef, useState } from "react";
import { Button, message } from "antd";
import { CheckOutlined, CopyOutlined } from "@ant-design/icons";
import { copyToClipboard } from "@/utils/clipboard";

interface CopyButtonProps {
  /** 待复制内容提供函数（点击时求值，必填） */
  getText: () => string;
  /** 复制内容的展示名（提示文案用，如 "YAML"、"文件内容"） */
  label?: string;
  /** 按钮尺寸（antd size） */
  size?: "small" | "middle" | "large";
  /** 是否禁用（内容为空 / 加载中等场景由调用方判断） */
  disabled?: boolean;
}

/** 「已复制」反馈的展示时长（毫秒） */
const COPIED_FEEDBACK_MS = 2000;

export default function CopyButton({
  getText,
  label = "内容",
  size,
  disabled,
}: CopyButtonProps) {
  const [copied, setCopied] = useState(false);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // 卸载或重新计时前清理，避免定时器写已卸载组件的状态
  useEffect(() => {
    return () => {
      if (timerRef.current) {
        clearTimeout(timerRef.current);
      }
    };
  }, []);

  const handleCopy = async () => {
    const ok = await copyToClipboard(getText());
    if (!ok) {
      message.error("复制失败，请手动选择文本复制");
      return;
    }
    message.success(`${label}已复制到剪贴板`);
    setCopied(true);
    if (timerRef.current) {
      clearTimeout(timerRef.current);
    }
    timerRef.current = setTimeout(() => setCopied(false), COPIED_FEEDBACK_MS);
  };

  return (
    <Button
      size={size}
      disabled={disabled}
      icon={copied ? <CheckOutlined /> : <CopyOutlined />}
      onClick={handleCopy}
    >
      {copied ? "已复制" : "复制"}
    </Button>
  );
}
