/** 全局背景：动态光斑（参考 Go Dock 液态玻璃背景场景） */
export default function BackgroundLayer() {
  return (
    <div className="gpt-bg" aria-hidden>
      <div className="gpt-bg-blob gpt-bg-blob--1" />
      <div className="gpt-bg-blob gpt-bg-blob--2" />
      <div className="gpt-bg-blob gpt-bg-blob--3" />
      <div className="gpt-bg-blob gpt-bg-blob--4" />
    </div>
  );
}
