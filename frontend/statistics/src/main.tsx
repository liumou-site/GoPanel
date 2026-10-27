/** 统计站入口：React 19 + antd 6（与管理端同栈） */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { ConfigProvider, App as AntApp, theme } from "antd";
import zhCN from "antd/locale/zh_CN";
import StatisticsPage from "@/views/StatisticsPage";
import "antd/dist/reset.css";
import "@/styles/app.css";

/** 默认跟随系统明暗主题（统计页是公开页面，不做手动切换） */
const prefersDark =
  typeof window !== "undefined" &&
  window.matchMedia?.("(prefers-color-scheme: dark)").matches;

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ConfigProvider
      locale={zhCN}
      theme={{
        algorithm: prefersDark ? theme.darkAlgorithm : theme.defaultAlgorithm,
        token: { colorPrimary: "#1677ff", borderRadius: 8 },
      }}
    >
      <AntApp>
        <StatisticsPage />
      </AntApp>
    </ConfigProvider>
  </StrictMode>,
);
