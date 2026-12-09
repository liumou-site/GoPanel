// 首屏前同步主题，避免 React 挂载时闪一下白/黑（与 ThemeContext 同一套逻辑）。
// 独立成文件而不是内联在 index.html：CSP 的 script-src 'self' 会拦截内联脚本。
(function () {
  try {
    var saved = localStorage.getItem("gopanel-statistics-theme");
    var dark = saved
      ? saved === "dark"
      : window.matchMedia("(prefers-color-scheme: dark)").matches;
    document.documentElement.dataset.theme = dark ? "dark" : "light";
  } catch {
    document.documentElement.dataset.theme = "dark";
  }
})();
