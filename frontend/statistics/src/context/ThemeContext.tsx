/**
 * 统计站主题上下文 — 与管理中心同一套液态玻璃主题（明暗切换 + 本地持久化）
 *
 * 与中心侧的差异：统计站是公开只读页面，没有布局 / 侧栏设置，
 * 只保留明暗模式；未手动设置过时跟随系统偏好。
 */
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from "react";
import { ConfigProvider, theme as antdTheme } from "antd";
import zhCN from "antd/locale/zh_CN";

interface ThemeContextValue {
  isDark: boolean;
  toggleTheme: () => void;
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

/** 持久化键（与 index.html 的启动脚本、管理中心键名区分） */
const THEME_KEY = "gopanel-statistics-theme";

const FONT_STACK =
  '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, "PingFang SC", "HarmonyOS Sans SC", "Microsoft YaHei", sans-serif';

function initIsDark(): boolean {
  try {
    const saved = localStorage.getItem(THEME_KEY);
    if (saved === "dark" || saved === "light") return saved === "dark";
  } catch {
    // ignore
  }
  return typeof window !== "undefined"
    ? Boolean(window.matchMedia?.("(prefers-color-scheme: dark)").matches)
    : true;
}

/** 共用 token：主色 #0a84ff、辅助紫 #5e5ce6、大圆角（22/14） */
const sharedToken = {
  colorPrimary: "#0a84ff",
  colorInfo: "#0a84ff",
  colorSuccess: "#30d158",
  colorWarning: "#ffd60a",
  colorError: "#ff453a",
  borderRadius: 14,
  borderRadiusLG: 22,
  fontFamily: FONT_STACK,
};

const darkTheme = {
  algorithm: antdTheme.darkAlgorithm,
  token: {
    ...sharedToken,
    colorBgLayout: "rgba(10, 12, 20, 0.4)",
    colorBgContainer: "rgba(24, 28, 44, 0.55)",
    colorBgElevated: "rgba(20, 23, 36, 0.82)",
    colorText: "rgba(238, 242, 255, 0.92)",
    colorTextSecondary: "rgba(238, 242, 255, 0.6)",
    colorTextTertiary: "rgba(238, 242, 255, 0.38)",
    colorTextQuaternary: "rgba(238, 242, 255, 0.25)",
    colorBorder: "rgba(255, 255, 255, 0.12)",
    colorBorderSecondary: "rgba(255, 255, 255, 0.12)",
  },
  components: {
    Card: { colorBorderSecondary: "rgba(255, 255, 255, 0.12)" },
    Modal: { contentBg: "rgba(20, 23, 36, 0.82)", headerBg: "transparent" },
  },
};

const lightTheme = {
  algorithm: antdTheme.defaultAlgorithm,
  token: {
    ...sharedToken,
    colorBgLayout: "rgba(238, 241, 248, 0.4)",
    colorBgContainer: "rgba(255, 255, 255, 0.55)",
    colorBgElevated: "rgba(250, 250, 255, 0.82)",
    colorText: "rgba(18, 22, 38, 0.9)",
    colorTextSecondary: "rgba(18, 22, 38, 0.58)",
    colorTextTertiary: "rgba(18, 22, 38, 0.4)",
    colorTextQuaternary: "rgba(18, 22, 38, 0.25)",
    colorBorder: "rgba(255, 255, 255, 0.62)",
    colorBorderSecondary: "rgba(18, 22, 38, 0.12)",
  },
  components: {
    Card: { colorBorderSecondary: "rgba(255, 255, 255, 0.62)" },
    Modal: { contentBg: "rgba(250, 250, 255, 0.82)", headerBg: "transparent" },
  },
};

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [isDark, setIsDark] = useState<boolean>(initIsDark);

  const toggleTheme = useCallback(
    () =>
      setIsDark((prev) => {
        const next = !prev;
        try {
          localStorage.setItem(THEME_KEY, next ? "dark" : "light");
        } catch {
          // ignore
        }
        return next;
      }),
    [],
  );

  // global.css 的玻璃变量按 data-theme 切换，与 antd token 同步
  useEffect(() => {
    document.documentElement.dataset.theme = isDark ? "dark" : "light";
  }, [isDark]);

  const value = useMemo(() => ({ isDark, toggleTheme }), [isDark, toggleTheme]);
  const themeConfig = useMemo(
    () => (isDark ? darkTheme : lightTheme),
    [isDark],
  );

  return (
    <ThemeContext.Provider value={value}>
      <ConfigProvider locale={zhCN} theme={themeConfig}>
        {children}
      </ConfigProvider>
    </ThemeContext.Provider>
  );
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error("useTheme must be used within a ThemeProvider");
  return ctx;
}
