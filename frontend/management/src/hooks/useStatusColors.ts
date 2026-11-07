/**
 * 状态取色：成功 / 失败 / 警告的颜色统一从这里拿，保证跟随主题。
 *
 * 设计系统的状态种子色（#30d158 / #ff453a / #ffd60a，iOS 风格）按暗色背景调校，
 * 直接当文本色用只在暗色下可读；明色下用 antd 从种子色派生的加深变体
 * （colorXxxTextActive）。图标是「面」不是细文本，两种主题下状态本色都成立。
 */
import { theme } from "antd";
import { useTheme } from "@/context/ThemeContext";

export function useStatusColors() {
  const { isDark } = useTheme();
  const { token } = theme.useToken();
  return {
    /** 状态本色（图标 / 面状元素），明暗通用 */
    success: token.colorSuccess,
    error: token.colorError,
    warning: token.colorWarning,
    /** 状态文本色（正文 / 数值），按明暗主题保证对比度 */
    successText: isDark ? token.colorSuccess : token.colorSuccessTextActive,
    errorText: isDark ? token.colorError : token.colorErrorTextActive,
    warningText: isDark ? token.colorWarning : token.colorWarningTextActive,
  };
}
