/**
 * 路由守卫与公共加载态
 * 从 index.tsx 抽离，避免路由表文件超过行数限制
 */
import { useEffect, type ReactNode } from "react";
import { Navigate, useLocation } from "react-router-dom";
import { Spin } from "antd";
import NProgress from "nprogress";
import { DEFAULT_LOGIN_PATH, useAuth } from "@/context/AuthContext";

/** 页面加载占位 */
export const Loading = () => (
  <div
    style={{
      display: "flex",
      justifyContent: "center",
      alignItems: "center",
      height: "100%",
    }}
  >
    <Spin size="large" />
  </div>
);

/**
 * 路由级入口守卫
 *
 * 两个职责（顺序不可颠倒）：
 * 1. 未完成初始化（首次部署）时，任何页面都先进入安装向导 —— 系统尚无可用账号，
 *    直接展示登录页只会让用户面对一个登不进去的表单；
 * 2. 初始化完成后再按登录状态区分：已登录进后台，未登录进登录页。
 *
 * 入口状态查询完成前返回 Loading：否则「未初始化」的判定会在查询返回前
 * 短暂按「已初始化」处理，导致登录页闪现一下再被跳转。
 */
export function EntryGuard({
  children,
}: {
  children: ReactNode; /** 子路由内容 */
}) {
  const { token, loginPath, installed, entryReady, setupPath } = useAuth();
  const location = useLocation();
  if (!entryReady) return <Loading />;
  if (!installed) {
    const redirect = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`${setupPath}?redirect=${redirect}`} replace />;
  }
  if (!token) {
    const redirect = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`${loginPath}?redirect=${redirect}`} replace />;
  }
  return <>{children}</>;
}

/**
 * 安装向导守卫
 *
 * 系统已完成初始化时 `/setup` 已无意义（后端也会返回「已经安装过了」），
 * 因此直接送回登录页；未完成初始化时正常展示向导。
 */
export function SetupEntry({
  children,
}: {
  children: ReactNode; /** 安装向导子内容 */
}) {
  const { installed, entryReady, loginPath } = useAuth();
  if (!entryReady) return <Loading />;
  if (installed) return <Navigate to={loginPath} replace />;
  return <>{children}</>;
}

/**
 * 登录页守卫（安全入口）
 *
 * 后端启用安全入口后，登录页只应出现在 `#/<随机路径>/login`：
 * 前端从当前 URL / 本地记忆解析出随机路径（loginPath 不再是 /login）时，
 * 把旧的 `/login` 地址重定向到随机路径，避免用户从书签或历史记录进入旧地址。
 *
 * 若地址与本地均无随机路径（首次访问 / 路径已重置），则仍渲染登录页，
 * 由登录页组件按安全入口状态渲染拦截引导（不显示登录表单）。
 */
export function LoginEntry({
  children,
}: {
  children: ReactNode; /** 登录页面内容 */
}) {
  const { loginPath } = useAuth();
  const location = useLocation();
  if (
    loginPath !== DEFAULT_LOGIN_PATH &&
    location.pathname === DEFAULT_LOGIN_PATH
  ) {
    return <Navigate to={`${loginPath}${location.search}`} replace />;
  }
  return <>{children}</>;
}

/** 路由切换进度条 */
export function NProgressGate() {
  const location = useLocation();
  useEffect(() => {
    NProgress.start();
    NProgress.done();
  }, [location]);
  return null;
}
