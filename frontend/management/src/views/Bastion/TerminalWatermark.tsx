/**
 * 终端水印浮层
 *
 * 纯前端叠加层：把「谁 · 哪台机 · 什么时候」以半透明文本平铺在终端上方，
 * 用于威慑截图外传与事后溯源。它不拦截鼠标事件（pointer-events: none），
 * 不影响复制粘贴与终端交互。
 *
 * 文本由后端渲染好下发（占位符 {user}/{host}/{ip}/{time} 已在服务端替换），
 * 前端只负责排版与样式，避免两边各有一套占位符规则。
 */
import type { CSSProperties } from "react";

/** 水印配置（与后端 WS 文本帧字段一致） */
export interface WatermarkConfig {
  /** 水印文本 */
  text: string;
  /** 不透明度百分比（5-60） */
  opacity: number;
  /** 字号（10-32） */
  font_size: number;
  /** 样式 diagonal（斜向）/ tile（水平） */
  style: "diagonal" | "tile";
}

/** 水印单元重复次数：够铺满常见分辨率即可，过多只会增加渲染负担 */
const REPEAT_COUNT = 64;

export default function TerminalWatermark({
  config,
}: {
  /** 水印配置（null 表示不叠加） */
  config: WatermarkConfig | null;
}) {
  if (!config || !config.text) return null;

  const alpha = Math.min(60, Math.max(5, config.opacity)) / 100;
  const color = `rgba(255, 255, 255, ${alpha})`;
  const layerStyle: CSSProperties = {
    position: "absolute",
    inset: 0,
    display: "flex",
    flexWrap: "wrap",
    alignContent: "center",
    justifyContent: "center",
    gap: config.style === "tile" ? "28px 36px" : "64px 56px",
    pointerEvents: "none",
    userSelect: "none",
    overflow: "hidden",
    zIndex: 5,
  };
  const itemStyle: CSSProperties = {
    color,
    fontSize: `${Math.min(32, Math.max(10, config.font_size))}px`,
    whiteSpace: "nowrap",
    transform: config.style === "diagonal" ? "rotate(-24deg)" : undefined,
    fontFamily: "Menlo, Consolas, 'Courier New', monospace",
  };

  return (
    <div
      className="bastion-terminal-watermark"
      style={layerStyle}
      aria-hidden="true"
    >
      {Array.from({ length: REPEAT_COUNT }, (_, i) => (
        <span key={i} style={itemStyle}>
          {config.text}
        </span>
      ))}
    </div>
  );
}
