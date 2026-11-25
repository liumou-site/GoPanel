/**
 * 统计站主题上下文 — 与管理中心同一套液态玻璃主题（明暗切换 + 本地持久化）
 *
 * 与中心侧的差异：统计站是公开只读页面，没有布局 / 侧栏设置，
 * 保留明暗模式 + 明亮主题文字对比度档位；未手动设置过时跟随系统偏好。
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

/** 明亮主题文字对比度档位（与管理中心同名同形，见 tokens.css 的 data-text-mode） */
export type TextContrast = "soft" | "standard" | "vivid";

interface ThemeContextValue {
  isDark: boolean;
  toggleTheme: () => void;
  /** 明亮主题文字对比度档位（深色主题下不生效） */
  textContrast: TextContrast;
  setTextContrast: (v: TextContrast) => void;
}

const ThemeContext = createContext<ThemeContextValue | undefined>(undefined);

/** 持久化键（与 index.html 的启动脚本、管理中心键名区分） */
const THEME_KEY = "gopanel-statistics-theme";
/** 明亮主题文字对比度持久化键 */
const TEXT_CONTRAST_KEY = "gopanel-statistics-text-contrast";

const TEXT_CONTRASTS: TextContrast[] = ["soft", "standard", "vivid"];

/** 明亮主题 antd 文字令牌随对比度档位联动（与 CSS 令牌保持同源数值） */
const LIGHT_TEXT_TOKENS: Record<
  TextContrast,
  { main: number; secondary: number; tertiary: number; quaternary: number }
> = {
  soft: { main: 0.9, secondary: 0.58, tertiary: 0.4, quaternary: 0.25 },
  standard: { main: 0.96, secondary: 0.66, tertiary: 0.48, quaternary: 0.32 },
  vivid: { main: 1, secondary: 0.76, tertiary: 0.56, quaternary: 0.4 },
};

function initTextContrast(): TextContrast {
  try {
    const saved = localStorage.getItem(TEXT_CONTRAST_KEY);
    if (saved && TEXT_CONTRASTS.includes(saved as TextContrast)) {
      return saved as TextContrast;
    }
  } catch {
    // ignore
  }
  return "standard";
}

function persistTextContrast(v: TextContrast) {
  try {
    localStorage.setItem(TEXT_CONTRAST_KEY, v);
  } catch {
    // ignore
  }
}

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

function buildLightTheme(textContrast: TextContrast) {
  const text = LIGHT_TEXT_TOKENS[textContrast];
  return {
    algorithm: antdTheme.defaultAlgorithm,
    token: {
      ...sharedToken,
      colorBgLayout: "rgba(238, 241, 248, 0.4)",
      colorBgContainer: "rgba(255, 255, 255, 0.55)",
      colorBgElevated: "rgba(250, 250, 255, 0.82)",
      colorText: `rgba(18, 22, 38, ${text.main})`,
      colorTextSecondary: `rgba(18, 22, 38, ${text.secondary})`,
      colorTextTertiary: `rgba(18, 22, 38, ${text.tertiary})`,
      colorTextQuaternary: `rgba(18, 22, 38, ${text.quaternary})`,
      colorBorder: "rgba(255, 255, 255, 0.62)",
      colorBorderSecondary: "rgba(18, 22, 38, 0.12)",
    },
    components: {
      Card: { colorBorderSecondary: "rgba(255, 255, 255, 0.62)" },
      Modal: {
        contentBg: "rgba(250, 250, 255, 0.82)",
        headerBg: "transparent",
      },
    },
  };
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [isDark, setIsDark] = useState<boolean>(initIsDark);
  const [textContrast, setTextContrastState] =
    useState<TextContrast>(initTextContrast);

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

  const setTextContrast = useCallback((v: TextContrast) => {
    setTextContrastState(v);
    persistTextContrast(v);
  }, []);

  // global.css 的玻璃变量按 data-theme 切换，与 antd token 同步；
  // 明亮主题文字对比度档位按 data-text-mode 切换
  useEffect(() => {
    document.documentElement.dataset.theme = isDark ? "dark" : "light";
  }, [isDark]);

  useEffect(() => {
    document.documentElement.dataset.textMode = textContrast;
  }, [textContrast]);

  const value = useMemo(
    () => ({ isDark, toggleTheme, textContrast, setTextContrast }),
    [isDark, toggleTheme, textContrast, setTextContrast],
  );
  const themeConfig = useMemo(
    () => (isDark ? darkTheme : buildLightTheme(textContrast)),
    [isDark, textContrast],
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
