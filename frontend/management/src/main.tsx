import React from "react";
import ReactDOM from "react-dom/client";
import { HashRouter } from "react-router-dom";
import { App as AntdApp } from "antd";
import App from "./App";
import { ThemeProvider } from "./context/ThemeContext";
import { AuthProvider } from "./context/AuthContext";
import "./styles/global.css";
import "./styles/global_pages.css";
import "./styles/glass.css";
import "./styles/glass_layout.css";

/** 移除首屏兜底占位（index.html 中的 #boot-placeholder），避免与 React 渲染内容重叠 */
function removeBootPlaceholder() {
  try {
    document.getElementById("boot-placeholder")?.remove();
  } catch {
    // ignore
  }
}

removeBootPlaceholder();

let lastErrorMsg = "";
let lastErrorAt = 0;
window.addEventListener("unhandledrejection", (event) => {
  const reason = event.reason;
  console.error("[GoPanel] 未处理的 Promise 异常", reason, event);
  const msg = reason instanceof Error ? reason.message : String(reason ?? "");
  if (!msg) return;
  const now = Date.now();
  if (msg === lastErrorMsg && now - lastErrorAt < 800) return;
  lastErrorMsg = msg;
  lastErrorAt = now;
  import("antd").then(({ message }) => message.error(msg));
});

// 全局脚本错误（含动态 chunk 加载失败）：部署更新后旧页面引用已不存在的
// 资源时会白屏且只有零散报错，这里统一输出带来源与行列号的排查日志
window.addEventListener(
  "error",
  (event) => {
    const el = event.target as
      (HTMLElement & { src?: string; href?: string }) | null;
    if (el && (el.src || el.href)) {
      console.error("[GoPanel] 静态资源加载失败", {
        tag: el.tagName,
        url: el.src || el.href,
        hint: "部署更新后请强制刷新（Ctrl/Cmd+Shift+R）清理旧 chunk 缓存",
      });
      return;
    }
    console.error("[GoPanel] 全局脚本错误", {
      message: event.message,
      source: event.filename,
      line: event.lineno,
      column: event.colno,
      error: event.error,
    });
  },
  true,
);

ReactDOM.createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <ThemeProvider>
      <HashRouter>
        <AuthProvider>
          <AntdApp>
            <App />
          </AntdApp>
        </AuthProvider>
      </HashRouter>
    </ThemeProvider>
  </React.StrictMode>,
);
