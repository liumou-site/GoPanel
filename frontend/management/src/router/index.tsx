/**
 * 路由表 — hash 模式 + 登录守卫 + 惰性加载
 *
 * 仅保留后端（gin 版）已实现的域：仪表盘 / 反向代理 / 证书 / 应用商店 /
 * Docker / 防火墙 / 端口 / SSH / 堡垒机 / 主机节点 / 安全入口 / 跨域 /
 * IP 名单 / 任务中心 / 升级。后端尚未迁移的功能（云服务、工具箱、
 * 用户与角色管理、二次验证等）不在路由表中，避免 404 死链。
 */
import { lazy, Suspense, type ReactNode } from "react";
import { Navigate, useRoutes } from "react-router-dom";
import NProgress from "nprogress";
import AppLayout from "@/components/AppLayout";
import ResultPage from "@/components/Result";
import ErrorBoundary from "@/components/ErrorBoundary";
import {
  EntryGuard,
  Loading,
  LoginEntry,
  NProgressGate,
  SetupEntry,
} from "./guards";
import "nprogress/nprogress.css";

const lazyEl = (
  Comp: React.LazyExoticComponent<React.ComponentType>,
): ReactNode => (
  <ErrorBoundary>
    <Suspense fallback={<Loading />}>
      <Comp />
    </Suspense>
  </ErrorBoundary>
);

// ==================== 公开页面 ====================
const LoginPage = lazy(() => import("@/views/Login"));
const Setup = lazy(() => import("@/views/Setup"));

// ==================== 仪表盘 ====================
const DashboardIndex = lazy(() => import("@/views/Dashboard"));

// ==================== 个人设置 ====================
const UserPassword = lazy(() => import("@/views/User/UserPassword"));

// ==================== manager ====================
const ManagerIpWhitelist = lazy(() => import("@/views/IpWhitelist"));
const ManagerIpBlacklist = lazy(() => import("@/views/IpBlacklist"));
const ManagerOperationLog = lazy(() => import("@/views/OperationLog"));
const ManagerSafeEntry = lazy(() => import("@/views/SafeEntry"));
const ManagerHostAllowlist = lazy(() => import("@/views/HostAllowlist"));
const ManagerCors = lazy(() => import("@/views/Cors"));
const ManagerDocker = lazy(() => import("@/views/Container"));
const ManagerDatabase = lazy(() => import("@/views/Database"));
const ManagerFile = lazy(() => import("@/views/File"));
const ManagerFirewall = lazy(() => import("@/views/Firewall"));
const ManagerWaf = lazy(() => import("@/views/Waf"));
const ManagerVirus = lazy(() => import("@/views/Virus"));
const ManagerPort = lazy(() => import("@/views/Port"));
const ManagerSystemCheck = lazy(() => import("@/views/SystemCheck"));
const ManagerCron = lazy(() => import("@/views/Cron"));
const ManagerSSH = lazy(() => import("@/views/SSH"));
const ManagerBastion = lazy(() => import("@/views/Bastion"));
const ManagerDesktop = lazy(() => import("@/views/Desktop"));
const ManagerStore = lazy(() => import("@/views/Store"));
const ManagerDns = lazy(() => import("@/views/Dns"));
const ManagerDnsAccounts = lazy(() => import("@/views/DnsAccounts"));
const ManagerCertificate = lazy(() => import("@/views/Certificate"));
const ManagerHostNodes = lazy(() => import("@/views/HostNodes"));
const ManagerUpgrade = lazy(() => import("@/views/Upgrade"));
const ManagerServices = lazy(() => import("@/views/Services"));
const ManagerSystemd = lazy(() => import("@/views/SystemdServices"));
const ManagerAbout = lazy(() => import("@/views/About"));
const ManagerSettings = lazy(() => import("@/views/Settings"));
const ManagerAutomation = lazy(() => import("@/views/Automation"));
const ManagerTasks = lazy(() => import("@/views/Tasks"));
const ManagerNotifyCenter = lazy(() => import("@/views/NotifyCenter"));
const ManagerUpstream = lazy(() => import("@/views/Upstream"));
const ManagerReverseProxy = lazy(() => import("@/views/ReverseProxy"));
const ManagerImportExport = lazy(() => import("@/views/ImportExport"));
const ManagerRoute = lazy(() => import("@/views/Route"));
const ManagerBackup = lazy(() => import("@/views/Backup"));
const ManagerAiPlatform = lazy(() => import("@/views/AiPlatform"));
const ManagerAiAccount = lazy(() => import("@/views/AiAccount"));
const ManagerAiTools = lazy(() => import("@/views/AiTools"));

// ==================== 验证码展示页（后端 /auth/captcha 提供图片） ====================
const CaptchaDefault = lazy(() => import("@/views/Captcha/CaptchaDefault"));

// ==================== 堡垒机 Web 终端（新标签页全屏，一次性票据鉴权） ====================
const BastionTerminal = lazy(() => import("@/views/Bastion/Terminal"));

// ==================== Docker 容器 Web 终端（新标签页全屏，一次性票据鉴权） ====================
const DockerTerminal = lazy(() => import("@/views/Container/Terminal"));
const DatabaseTerminal = lazy(() => import("@/views/Database/Terminal"));

// ==================== 宿主机 Web 终端（新标签页全屏，一次性票据鉴权） ====================
const HostTerminal = lazy(() => import("@/views/SSH/Terminal"));

// ==================== 宿主机远程桌面（新标签页全屏，一次性票据鉴权） ====================
const DesktopTerminal = lazy(() => import("@/views/Desktop/Terminal"));

// ==================== error ====================
const Error403 = lazy(() => import("@/views/Error/Error403"));
const Error404 = lazy(() => import("@/views/Error/Error404"));
const Error500 = lazy(() => import("@/views/Error/Error500"));
// 安全入口引导页：启用安全入口后未登录访问端口时进入（后端 /auth/safe-entry-guide 提供文案）
const SafeEntryGuidePage = lazy(() => import("@/views/Error/ErrorSafeEntry"));

export default function AppRouter() {
  NProgress.configure({ showSpinner: false });
  return useRoutes([
    {
      path: "/login",
      element: (
        <LoginEntry>
          <LoginPage />
        </LoginEntry>
      ),
    },
    {
      path: "/setup",
      element: <SetupEntry>{lazyEl(Setup)}</SetupEntry>,
    },
    { path: "/captcha", element: lazyEl(CaptchaDefault) },
    { path: "/bastion/terminal/:uuid", element: lazyEl(BastionTerminal) },
    { path: "/docker/terminal/:id", element: lazyEl(DockerTerminal) },
    { path: "/database/terminal/:id", element: lazyEl(DatabaseTerminal) },
    { path: "/ssh/terminal", element: lazyEl(HostTerminal) },
    { path: "/desktop/terminal", element: lazyEl(DesktopTerminal) },
    { path: "/error/403", element: lazyEl(Error403) },
    { path: "/error/404", element: lazyEl(Error404) },
    { path: "/error/500", element: lazyEl(Error500) },
    { path: "/error/safe-entry", element: lazyEl(SafeEntryGuidePage) },
    {
      path: "/",
      element: (
        <EntryGuard>
          <NProgressGate />
          <AppLayout />
        </EntryGuard>
      ),
      children: [
        { index: true, element: <Navigate to="/dashboard/index" replace /> },
        { path: "dashboard/index", element: lazyEl(DashboardIndex) },

        // 网站服务
        { path: "manager/upstream", element: lazyEl(ManagerUpstream) },
        { path: "manager/proxy", element: lazyEl(ManagerReverseProxy) },
        { path: "manager/services", element: lazyEl(ManagerServices) },
        { path: "manager/dns/accounts", element: lazyEl(ManagerDnsAccounts) },
        { path: "manager/dns", element: lazyEl(ManagerDns) },
        { path: "manager/certificate", element: lazyEl(ManagerCertificate) },

        // 应用
        { path: "manager/store", element: lazyEl(ManagerStore) },
        { path: "manager/container", element: lazyEl(ManagerDocker) },
        { path: "manager/database", element: lazyEl(ManagerDatabase) },
        { path: "manager/file", element: lazyEl(ManagerFile) },
        { path: "manager/backup", element: lazyEl(ManagerBackup) },
        { path: "manager/import-export", element: lazyEl(ManagerImportExport) },
        { path: "manager/ai-accounts", element: lazyEl(ManagerAiAccount) },
        { path: "manager/ai-platforms", element: lazyEl(ManagerAiPlatform) },
        { path: "manager/ai-tools", element: lazyEl(ManagerAiTools) },

        // 安全
        { path: "manager/safe_entry", element: lazyEl(ManagerSafeEntry) },
        {
          path: "manager/host_allowlist",
          element: lazyEl(ManagerHostAllowlist),
        },
        { path: "manager/cors", element: lazyEl(ManagerCors) },
        { path: "manager/ip_whitelist", element: lazyEl(ManagerIpWhitelist) },
        { path: "manager/ip_blacklist", element: lazyEl(ManagerIpBlacklist) },
        { path: "manager/firewall", element: lazyEl(ManagerFirewall) },
        { path: "manager/waf", element: lazyEl(ManagerWaf) },
        { path: "manager/virus", element: lazyEl(ManagerVirus) },
        { path: "manager/ssh", element: lazyEl(ManagerSSH) },
        { path: "manager/bastion", element: lazyEl(ManagerBastion) },
        { path: "manager/desktop", element: lazyEl(ManagerDesktop) },

        // 主机
        { path: "manager/hostnodes", element: lazyEl(ManagerHostNodes) },
        { path: "manager/port", element: lazyEl(ManagerPort) },
        { path: "manager/system-check", element: lazyEl(ManagerSystemCheck) },
        { path: "manager/route", element: lazyEl(ManagerRoute) },
        { path: "manager/systemd", element: lazyEl(ManagerSystemd) },
        { path: "manager/cron", element: lazyEl(ManagerCron) },

        // 系统
        { path: "manager/operation-log", element: lazyEl(ManagerOperationLog) },
        { path: "manager/tasks", element: lazyEl(ManagerTasks) },
        { path: "manager/notify-center", element: lazyEl(ManagerNotifyCenter) },
        { path: "manager/settings", element: lazyEl(ManagerSettings) },
        { path: "manager/automation", element: lazyEl(ManagerAutomation) },
        { path: "manager/upgrade", element: lazyEl(ManagerUpgrade) },
        { path: "manager/about", element: lazyEl(ManagerAbout) },

        // 个人设置（不在侧边菜单展示，从头像下拉进入）
        { path: "user/password", element: lazyEl(UserPassword) },
      ],
    },
    // 安全入口随机路径下的登录页（同组件，不同 URL）
    { path: "/:entry/login", element: lazyEl(LoginPage) },
    { path: "*", element: <ResultPage status="404" /> },
  ]);
}
