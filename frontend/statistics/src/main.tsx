/** 统计站入口：React 19 + antd 6（与管理端同栈） */
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App as AntApp } from "antd";
import { ThemeProvider } from "@/context/ThemeContext";
import StatisticsPage from "@/views/StatisticsPage";
import "antd/dist/reset.css";
import "@/styles/tokens.css";
import "@/styles/app.css";

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider>
      <AntApp>
        <StatisticsPage />
      </AntApp>
    </ThemeProvider>
  </StrictMode>,
);
