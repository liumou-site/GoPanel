/**
 * 主题上下文 — 明暗主题 + 布局设置
 *
 * 设计令牌参考 Go Dock 液态玻璃设计系统（iOS 26 风格）：
 *   主色 #0a84ff · 辅助紫 #5e5ce6 · 大圆角（22/14px）· 毛玻璃半透明表面
 * 暗色为默认主题；用户切换后持久化到 localStorage。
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

export type LayoutMode = "side" | "top" | "mix";

/** 明亮主题文字对比度档位（仅作用于浅色主题，见 global.css 的 data-text-mode） */
export type TextContrast = "soft" | "standard" | "vivid";

export interface ThemeSettings {
  layout: LayoutMode; /** 布局模式：侧边/顶部/混合 */
  showBreadcrumb: boolean; /** 是否显示面包屑 */
  showFooter: boolean; /** 是否显示页脚 */
  isSidebarCompact: boolean; /** 侧边栏是否紧凑模式 */
  /** 玻璃表面透明度（0.3-0.9，越大越不透明） */
  glassAlpha: number;
  /** 明亮主题文字对比度档位：柔和 / 标准（默认） / 高对比 */
  textContrast: TextContrast;
}

interface ThemeContextType {
  isDark: boolean; /** 当前是否暗色主题 */
  toggleTheme: () => void; /** 切换明暗主题 */
  settings: ThemeSettings; /** 当前主题设置 */
  setSettings: (s: Partial<ThemeSettings>) => void; /** 批量更新主题设置 */
  setSettingPanelOpen: (open: boolean) => void; /** 控制设置面板开合 */
  settingPanelOpen: boolean; /** 设置面板是否打开 */
}

const ThemeContext = createContext<ThemeContextType | undefined>(undefined);

const defaultSettings: ThemeSettings = {
  layout: "side",
  showBreadcrumb: true,
  showFooter: true,
  isSidebarCompact: false,
  glassAlpha: 0.5,
  textContrast: "standard",
};

/** 主题持久化键 */
const THEME_KEY = "gopanel-admin-theme";
/** 主题设置持久化键（布局 / 玻璃透明度 / 文字对比度） */
const SETTINGS_KEY = "gopanel-admin-theme-settings";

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

/** 从 localStorage 读取持久化设置（损坏 / 缺键时逐项回落默认值） */
function initSettings(): ThemeSettings {
  try {
    const raw = localStorage.getItem(SETTINGS_KEY);
    if (!raw) return defaultSettings;
    const saved = JSON.parse(raw) as Partial<ThemeSettings>;
    return {
      ...defaultSettings,
      ...saved,
      textContrast: TEXT_CONTRASTS.includes(saved.textContrast as TextContrast)
        ? (saved.textContrast as TextContrast)
        : defaultSettings.textContrast,
    };
  } catch {
    return defaultSettings;
  }
}

/** 系统字体栈（玻璃设计系统使用 SF Pro 系字体栈，中文回退系统字体） */
const FONT_STACK =
  '-apple-system, BlinkMacSystemFont, "SF Pro Text", "Segoe UI", Roboto, "PingFang SC", "HarmonyOS Sans SC", "Microsoft YaHei", sans-serif';

function initIsDark(): boolean {
  try {
    return localStorage.getItem(THEME_KEY) !== "light"; // 默认暗色
  } catch {
    return true;
  }
}

function persistTheme(isDark: boolean) {
  try {
    localStorage.setItem(THEME_KEY, isDark ? "dark" : "light");
  } catch {
    // ignore
  }
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [isDark, setIsDark] = useState<boolean>(initIsDark);
  const [settings, setSettingsState] = useState<ThemeSettings>(initSettings);
  const [settingPanelOpen, setSettingPanelOpen] = useState(false);

  const toggleTheme = useCallback(
    () =>
      setIsDark((v) => {
        const next = !v;
        persistTheme(next);
        return next;
      }),
    [],
  );

  const setSettings = useCallback((patch: Partial<ThemeSettings>) => {
    setSettingsState((prev) => {
      const next = { ...prev, ...patch };
      try {
        localStorage.setItem(SETTINGS_KEY, JSON.stringify(next));
      } catch {
        // ignore：隐私模式等场景写不进 localStorage，仅本次会话生效
      }
      return next;
    });
  }, []);

  // 同步到 DOM：global.css 的玻璃变量按 data-theme 切换
  useEffect(() => {
    document.documentElement.dataset.theme = isDark ? "dark" : "light";
  }, [isDark]);

  // 玻璃透明度：同步到 CSS 变量 --glass-alpha（用户在设置面板调节）
  useEffect(() => {
    const root = document.documentElement;
    root.style.setProperty("--glass-alpha", String(settings.glassAlpha));
  }, [settings.glassAlpha]);

  // 明亮主题文字对比度档位：同步到 DOM（CSS 令牌按 data-text-mode 切换）
  useEffect(() => {
    document.documentElement.dataset.textMode = settings.textContrast;
  }, [settings.textContrast]);

  const value = useMemo(
    () => ({
      isDark,
      toggleTheme,
      settings,
      setSettings,
      settingPanelOpen,
      setSettingPanelOpen,
    }),
    [isDark, settings, settingPanelOpen, toggleTheme, setSettings],
  );

  const darkTheme = {
    algorithm: antdTheme.darkAlgorithm,
    token: {
      colorPrimary: "#0a84ff",
      colorInfo: "#0a84ff",
      colorSuccess: "#30d158",
      colorWarning: "#ffd60a",
      colorError: "#ff453a",
      // 玻璃表面：半透明深蓝灰，让背景光斑透出
      colorBgLayout: "rgba(10, 12, 20, 0.4)",
      colorBgContainer: "rgba(24, 28, 44, 0.55)",
      colorBgElevated: "rgba(20, 23, 36, 0.82)",
      colorText: "rgba(238, 242, 255, 0.92)",
      colorTextSecondary: "rgba(238, 242, 255, 0.6)",
      colorTextTertiary: "rgba(238, 242, 255, 0.38)",
      colorTextQuaternary: "rgba(238, 242, 255, 0.25)",
      colorBorder: "rgba(255, 255, 255, 0.12)",
      colorBorderSecondary: "rgba(255, 255, 255, 0.12)",
      borderRadius: 14,
      borderRadiusLG: 22,
      fontFamily: FONT_STACK,
    },
    components: {
      Layout: {
        headerBg: "transparent",
        siderBg: "transparent",
        bodyBg: "transparent",
        footerBg: "transparent",
      },
      Menu: {
        itemBg: "transparent",
        subMenuItemBg: "transparent",
        itemSelectedBg: "rgba(10, 132, 255, 0.16)",
        itemSelectedColor: "#0a84ff",
        itemHoverBg: "rgba(255, 255, 255, 0.06)",
        darkItemBg: "transparent",
        darkSubMenuItemBg: "transparent",
        darkItemSelectedBg: "rgba(10, 132, 255, 0.16)",
        darkItemSelectedColor: "#0a84ff",
        itemBorderRadius: 12,
      },
      Table: {
        headerBg: "rgba(255, 255, 255, 0.04)",
        headerColor: "rgba(238, 242, 255, 0.6)",
        rowHoverBg: "rgba(10, 132, 255, 0.08)",
        borderColor: "rgba(255, 255, 255, 0.08)",
      },
      Card: {
        colorBorderSecondary: "rgba(255, 255, 255, 0.12)",
      },
      Modal: {
        contentBg: "rgba(20, 23, 36, 0.82)",
        headerBg: "transparent",
      },
    },
  };

  // 浅色主题 antd 令牌：文字四级色随对比度档位联动（与 CSS 的 data-text-mode 同源）
  const lightTheme = useMemo(() => {
    const text = LIGHT_TEXT_TOKENS[settings.textContrast];
    return {
      algorithm: antdTheme.defaultAlgorithm,
      token: {
        colorPrimary: "#0a84ff",
        colorInfo: "#0a84ff",
        colorSuccess: "#30d158",
        colorWarning: "#ffd60a",
        colorError: "#ff453a",
        // 玻璃表面：半透明白，让背景光斑透出
        colorBgLayout: "rgba(238, 241, 248, 0.4)",
        colorBgContainer: "rgba(255, 255, 255, 0.55)",
        colorBgElevated: "rgba(250, 250, 255, 0.82)",
        colorText: `rgba(18, 22, 38, ${text.main})`,
        colorTextSecondary: `rgba(18, 22, 38, ${text.secondary})`,
        colorTextTertiary: `rgba(18, 22, 38, ${text.tertiary})`,
        colorTextQuaternary: `rgba(18, 22, 38, ${text.quaternary})`,
        colorBorder: "rgba(255, 255, 255, 0.62)",
        colorBorderSecondary: "rgba(18, 22, 38, 0.12)",
        borderRadius: 14,
        borderRadiusLG: 22,
        fontFamily: FONT_STACK,
      },
      components: {
        Layout: {
          headerBg: "transparent",
          siderBg: "transparent",
          bodyBg: "transparent",
          footerBg: "transparent",
        },
        Menu: {
          itemBg: "transparent",
          subMenuItemBg: "transparent",
          itemSelectedBg: "rgba(10, 132, 255, 0.12)",
          itemSelectedColor: "#0a84ff",
          itemHoverBg: "rgba(18, 22, 38, 0.05)",
          itemBorderRadius: 12,
        },
        Table: {
          headerBg: "rgba(18, 22, 38, 0.03)",
          headerColor: `rgba(18, 22, 38, ${LIGHT_TEXT_TOKENS[settings.textContrast].secondary})`,
          rowHoverBg: "rgba(10, 132, 255, 0.06)",
          borderColor: "rgba(18, 22, 38, 0.08)",
        },
        Card: {
          colorBorderSecondary: "rgba(255, 255, 255, 0.62)",
        },
        Modal: {
          contentBg: "rgba(250, 250, 255, 0.82)",
          headerBg: "transparent",
        },
      },
    };
  }, [settings.textContrast]);

  const themeConfig = useMemo(
    () => (isDark ? darkTheme : lightTheme),
    [isDark, lightTheme],
  );

  return (
    <ThemeContext.Provider value={value}>
      <ConfigProvider locale={zhCN} theme={themeConfig}>
        {children}
      </ConfigProvider>
    </ThemeContext.Provider>
  );
}

export function useTheme(): ThemeContextType {
  const ctx = useContext(ThemeContext);
  if (!ctx) throw new Error("useTheme must be used within a ThemeProvider");
  return ctx;
}
