/**
 * 认证上下文 — token 存储 + 登录/登出 + 安全入口 + 安装状态
 *
 * 安全入口：后端启用后，登录页仅能通过 `#/<随机路径>/login` 访问。
 * 后端**不会下发**随机路径（未登录接口暴露入口会使安全入口失效），入口路径
 * 只能由用户在浏览器地址栏输入；前端从当前 URL / 本地记忆解析（getEntranceSegment），
 * 登录请求经 client 拦截器统一携带 EntranceCode 头，后端中间件校验一致才放行。
 * 未启用时 loginPath 回退为 `/login`，与既有行为完全一致。
 *
 * 安装状态：同一个接口同时下发系统是否已完成初始化。首次部署（尚未设置
 * 管理员账号密码）时前端不再渲染登录页，而是跳转到安装向导 `/setup`；
 * 初始化状态查询完成前不渲染任何路由，避免登录页一闪而过。
 *
 * 后端可达性：入口状态查询失败时先探测后端是否真正可达（/healthz）。
 * 后端进程未启动时反代会用前端 index.html 兜底返回 200，前端既不会 401
 * 也不会抛错，只会一直停在加载态；探测后给出明确提示，避免出现「页面正常
 * 但一直转圈/空白」的黑盒体验。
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
import { useNavigate } from "react-router-dom";
import { message } from "antd";
import {
  getCurrentUser,
  login as apiLogin,
  logout as apiLogout,
} from "@/api/auth";
import {
  getEntranceSegment,
  getToken,
  setLoginPath,
  setToken,
} from "@/api/client";
import { DEFAULT_LOGIN_PATH, DEFAULT_SETUP_PATH } from "./auth/entry";
import {
  readUserInfo,
  writeUserInfo,
  clearUserInfo,
  EMPTY_USER,
} from "./auth/storage";
import type { AuthContextType } from "./auth/types";
import { useEntryState } from "./auth/useEntryState";

export { DEFAULT_LOGIN_PATH, DEFAULT_SETUP_PATH };

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export function AuthProvider({ children }: { children: ReactNode }) {
  const { refreshEntry, ...entry } = useEntryState();
  const [token, setTokenState] = useState<string>(getToken);
  const [userInfo, setUserInfo] = useState(readUserInfo);
  const [loginPath, setLoginPathState] = useState(DEFAULT_LOGIN_PATH);
  // 验证码ID 的提交字段名：由登录页从 /auth/captcha 的 captchaIdent 写入，
  // 登录时按该键名回传，保证与后端校验读取的字段名始终一致
  const [captchaIdent, setCaptchaIdentState] = useState("captchaId");
  const navigate = useNavigate();

  // 入口状态查询完成后同步由后端决定的登录页路径
  useEffect(() => {
    if (entry.loginPath !== DEFAULT_LOGIN_PATH) {
      setLoginPathState(entry.loginPath);
    }
  }, [entry.loginPath]);

  // 未完成初始化：统一跳转安装向导（含直接从 /login 进入的情况），
  // 此时后端 /login 同样会 302 到向导，前端跳转只为避免出现登录页空白
  useEffect(() => {
    if (!entry.entryReady || entry.installed) return;
    const route = window.location.hash.replace(/^#/, "");
    if (route === entry.setupPath || route.startsWith(`${entry.setupPath}?`)) {
      return;
    }
    // 记录强制回向导：安装完成后若此处仍触发，说明入口状态未刷新（installed 旧值）
    console.warn("[GoPanel] 入口状态显示未安装，强制跳回安装向导", {
      route,
      setupPath: entry.setupPath,
    });
    navigate(entry.setupPath, { replace: true });
  }, [entry.entryReady, entry.installed, entry.setupPath, navigate]);

  const login = useCallback(
    async (
      user: string,
      pass: string,
      captchaId?: string,
      captchaCode?: string,
    ) => {
      // 验证码ID 以 captchaIdent 指定的键名提交（后端按同一键名读取）；
      // 无验证码可提交时（如接口未就绪）不写入该字段，交由后端给出明确错误
      const captchaFields: Record<string, string> = {};
      if (captchaIdent && captchaId) {
        captchaFields[captchaIdent] = captchaId;
      }
      // 入口段由 client 拦截器统一携带（EntranceCode 头）；此处取入口段
      // 仅用于登录成功后记忆登录路径（供登出 / 401 回跳）
      const entrance = getEntranceSegment();
      const result = await apiLogin(
        { user, pass, ...captchaFields, code: captchaCode },
        entrance || undefined,
      );
      if (entrance) {
        const lp = `/${entrance}/login`;
        setLoginPath(lp);
        setLoginPathState(lp);
      }
      setToken(result.token);
      // 角色必须来自后端正式 RBAC（/user/info），不能在登录响应里伪造
      // roles:["all"]；查询失败时保留空角色，由后续接口 403 暴露真实权限。
      let info = {
        id: 0,
        username: result.username || user,
        name: result.name || result.username || user,
        roles: [] as string[],
      };
      try {
        const current = await getCurrentUser();
        info = {
          ...info,
          ...current,
          roles: current.roles ?? [],
        };
      } catch (error) {
        console.warn("[GoPanel] 登录后读取用户角色失败，按空角色处理", error);
      }
      setTokenState(result.token);
      setUserInfo(info);
      writeUserInfo(info);
      return true;
    },
    [captchaIdent],
  );

  const logout = useCallback(() => {
    // 先吊销服务端登录态（此时本地 token 尚未清除，拦截器可正常携带
    // Bearer 头，后端据此吊销令牌并销毁 scs 会话）；请求失败（后端不可达、
    // 令牌已失效等）不阻断本地退出，避免出现「退不出去」的假死
    void apiLogout().catch(() => {
      // ignore：以本地清理与跳转为准
    });
    setToken("");
    setTokenState("");
    setUserInfo(EMPTY_USER);
    clearUserInfo();
    message.success("已退出登录");
    // 主动注销：跳转到安全登录入口（安全入口启用时为 #/<入口>/login，
    // 入口记忆在登录成功时写入 localStorage，此处不清除以便直接重新登录）
    navigate(loginPath, { replace: true });
  }, [navigate, loginPath]);

  const setCaptchaIdent = useCallback((ident: string) => {
    setCaptchaIdentState(ident || "captchaId");
  }, []);

  // 入口变更（安全入口管理页重置 / 开关）后同步：缓存供拦截器解析入口段，
  // 状态供登出回跳与 401 被动注销跳转使用；path 为 /login 时清除缓存
  const updateLoginPath = useCallback((path: string) => {
    setLoginPath(path);
    setLoginPathState(path || DEFAULT_LOGIN_PATH);
  }, []);

  const value = useMemo<AuthContextType>(
    () => ({
      token,
      userInfo,
      login,
      setCaptchaIdent,
      logout,
      updateLoginPath,
      safeEntryEnabled: entry.safeEntryEnabled,
      loginPath,
      installed: entry.installed,
      entryReady: entry.entryReady,
      setupPath: entry.setupPath,
      refreshEntry,
      dbType: entry.dbType,
      dbDatabase: entry.dbDatabase,
      backendHint: entry.backendHint,
    }),
    [
      token,
      userInfo,
      login,
      setCaptchaIdent,
      logout,
      updateLoginPath,
      loginPath,
      entry,
      refreshEntry,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextType {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used within an AuthProvider");
  return ctx;
}
