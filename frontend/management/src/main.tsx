import React from "react";
import ReactDOM from "react-dom/client";
import { HashRouter } from "react-router-dom";
import { App as AntdApp } from "antd";
import App from "./App";
import { ThemeProvider } from "./context/ThemeContext";
import { AuthProvider } from "./context/AuthContext";
import { NodeProvider } from "./context/NodeContext";
import { ModalBridge } from "./utils/themeModal";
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

/** 自动刷新标记：记录本次会话最近一次因产物失效触发的刷新时刻 */
const STALE_ASSET_RELOAD_KEY = "gopanel-stale-asset-reload-at";
/** 同一会话内两次自动刷新的最小间隔（避免服务端异常时反复刷新） */
const STALE_ASSET_RELOAD_COOLDOWN = 30_000;

/**
 * 产物失效自愈：部署更新后旧页面引用的 chunk / 样式已被新构建替换，
 * 表现为「静态资源加载失败」、样式 MIME 被拒，或懒加载路由 404。
 *
 * 这里自动刷新一次拿到最新入口（index.html 已改为 no-store，刷新即是最新清单）；
 * 用 sessionStorage 做冷却，最多每 30 秒自动刷新一次，避免异常时形成刷新循环。
 */
function recoverFromStaleAssets(reason: string) {
  try {
    const last = Number(sessionStorage.getItem(STALE_ASSET_RELOAD_KEY) || 0);
    if (Date.now() - last < STALE_ASSET_RELOAD_COOLDOWN) {
      return;
    }
    sessionStorage.setItem(STALE_ASSET_RELOAD_KEY, String(Date.now()));
  } catch {
    // 拿不到 sessionStorage（隐私模式等）时不做自动刷新，宁可让用户手动刷新
    return;
  }
  console.warn("[GoPanel] 检测到静态资源已失效，自动刷新加载新版本", {
    reason,
  });
  window.location.reload();
}

/** 是否为「动态 chunk 加载失败」类错误（各浏览器文案不一） */
function isChunkLoadError(msg: string): boolean {
  return /dynamically imported module|Importing a module script failed|Loading chunk|ChunkLoadError/i.test(
    msg,
  );
}

let lastErrorMsg = "";
let lastErrorAt = 0;
window.addEventListener("unhandledrejection", (event) => {
  const reason = event.reason;
  const msg = reason instanceof Error ? reason.message : String(reason ?? "");
  // 懒加载路由的 chunk 失效：刷新比弹错误更有用，且刷新后错误自然消失
  if (msg && isChunkLoadError(msg)) {
    console.error("[GoPanel] 路由 chunk 加载失败", reason, event);
    recoverFromStaleAssets(msg);
    return;
  }
  console.error("[GoPanel] 未处理的 Promise 异常", reason, event);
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
      // 只有脚本 / 样式表失效才说明是「部署后旧页面残留」，自动刷新一次即可恢复；
      // 图片等其它资源失败不该触发整页刷新
      if (el.tagName === "SCRIPT" || el.tagName === "LINK") {
        recoverFromStaleAssets(`资源加载失败：${el.src || el.href || ""}`);
      }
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
            <ModalBridge />
            <NodeProvider>
              <App />
            </NodeProvider>
          </AntdApp>
        </AuthProvider>
      </HashRouter>
    </ThemeProvider>
  </React.StrictMode>,
);
